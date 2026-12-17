package iteration

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// Exercise the shipping daemon over the socket, including a lost connection
// and an ungraceful death after the approved command has changed the disk.
func TestA7PackagedRecovery(t *testing.T) {
	bin := os.Getenv("A7_BINARY")
	if bin == "" {
		t.Skip("use scripts/verify-a7.sh")
	}
	if os.Getenv("OGMA_OFFLINE") != "1" {
		t.Fatal("offline only")
	}
	cfg, err := host.BuildIsolatedPreviewConfig(os.TempDir(), "a7", nil)
	check(t, err)
	defer os.RemoveAll(cfg.RootDir)
	cfg.Env["VERSTA_DEMO_FIXTURE"], err = filepath.Abs("../../ogma/testdata/fixture.mjs")
	check(t, err)
	cfg.Env["VERSTA_OGMA_CMD"] = os.Getenv("VERSTA_E2E_RUNTIME") + " --smol " + os.Getenv("VERSTA_E2E_OGMA")
	s := slot{cfg, bin}
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--daemon")
	cmd.Dir = cfg.RootDir
	for k, v := range cfg.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stderr = os.Stderr
	check(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	wait := func(label string, f func() bool) {
		t.Helper()
		for end := time.Now().Add(12 * time.Second); time.Now().Before(end); time.Sleep(40 * time.Millisecond) {
			if f() {
				return
			}
		}
		t.Fatal("timeout", label)
	}
	var status *daemon.StatusSnapshot
	refresh := func() bool {
		status, err = daemon.RequestStatus(ctx, cfg.SocketPath, "1/"+cfg.AppID)
		return err == nil && status.PID == cmd.Process.Pid
	}
	wait("private daemon", refresh)
	work, other := filepath.Join(cfg.RootDir, "first"), filepath.Join(cfg.RootDir, "other")
	check(t, os.Mkdir(work, 0700))
	check(t, os.Mkdir(other, 0700))
	var pending, running proto.Session
	snapshot := func(c client, id string) proto.Snapshot {
		var snap proto.Snapshot
		check(t, c.call(proto.MethodSessionGet, proto.SessionRef{SessionID: id}, &snap))
		return snap
	}
	approval := func(c client, id string) string {
		var snap proto.Snapshot
		wait("approval", func() bool { snap = snapshot(c, id); return len(snap.Approvals) == 1 })
		return snap.Approvals[0].ID
	}
	var original string
	check(t, s.connect(status.PID, func(c client) error {
		for x, dir := range map[*proto.Session]string{&pending: work, &running: other} {
			check(t, c.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: dir, Mode: "ask"}, x))
		}
		check(t, c.request(proto.MethodPrompt, proto.Prompt{SessionID: pending.ID, Text: "write blocked.txt no"}, nil, false))
		original = approval(c, pending.ID)
		var result proto.PromptResult
		check(t, c.request(proto.MethodPrompt, proto.Prompt{SessionID: pending.ID, Text: "write queued.txt later"}, &result, false))
		if !result.Queued {
			t.Fatal("prompt not queued")
		}
		// The probe already runs inside Seatbelt. Avoid nesting a second
		// sandbox around this fixed fixture command, still subject to approval.
		check(t, c.request(proto.MethodPrompt, proto.Prompt{SessionID: running.ID, Text: "run! echo once >> count.txt; echo $$ > pid; exec sleep 45"}, nil, false))
		return c.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: running.ID, ApprovalID: approval(c, running.ID), Allow: true}, nil)
	}))
	wait("disconnected with active write", func() bool {
		_, err := os.Stat(filepath.Join(other, "pid"))
		return err == nil && refresh() && status.ActiveClients == 0 && len(status.ManagedPIDs) > 0
	})
	pid, err := os.ReadFile(filepath.Join(other, "pid"))
	check(t, err)
	job, err := strconv.Atoi(strings.TrimSpace(string(pid)))
	check(t, err)
	if job <= 1 {
		t.Fatal("missing shell pid")
	}
	check(t, syscall.Kill(job, 0))
	check(t, s.connect(status.PID, func(c client) error {
		if approval(c, pending.ID) != original || !snapshot(c, running.ID).Running {
			t.Fatal("lost state across disconnect")
		}
		if err := c.call(proto.MethodBackup, proto.BackupFile{SessionID: running.ID, Path: filepath.Join(work, "busy.json")}, nil); err == nil {
			t.Fatal("backed up an active turn")
		}
		return nil
	}))
	check(t, cmd.Process.Kill())
	if err := cmd.Wait(); err == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL {
		t.Fatal("missing crash", err)
	}
	for _, p := range append(status.ManagedPIDs, job) {
		wait("old process cleanup", func() bool { return syscall.Kill(p, 0) == syscall.ESRCH })
	}
	t.Log("daemon killed, agent and command exited")
	backup := filepath.Join(cfg.RootDir, "saved.json")
	var restored proto.Session
	check(t, s.probe(ctx, func(c client) error {
		for _, id := range []string{pending.ID, running.ID} {
			snap := snapshot(c, id)
			if snap.Running || len(snap.Approvals) != 0 {
				t.Fatal("dead turn still active")
			}
			if id == pending.ID && (len(snap.Queued) != 1 || !snap.Queued[0].Paused) {
				t.Fatal("lost paused queue")
			}
			var events proto.EventPage
			check(t, c.call(proto.MethodEvents, proto.EventsQuery{SessionID: id}, &events))
			starts, ends := 0, 0
			for _, ev := range events.Events {
				switch ev.Type {
				case proto.EventTurnStart:
					starts++
				case proto.EventTurnEnd:
					var end proto.TurnEnd
					check(t, json.Unmarshal(ev.Data, &end))
					if end.Error == "" {
						t.Fatal("missing interruption")
					}
					ends++
				}
			}
			if starts != 1 || ends != 1 {
				t.Fatal("replayed or unfinished turn", starts, ends)
			}
		}
		check(t, c.call(proto.MethodDraftSet, proto.DraftSet{SessionID: pending.ID, Text: "recover draft"}, nil))
		check(t, c.call(proto.MethodBackup, proto.BackupFile{SessionID: pending.ID, Path: backup}, nil))
		check(t, c.call(proto.MethodRestore, proto.BackupFile{Path: backup, Cwd: work}, &restored))
		if restored.ID == pending.ID || restored.ID == "" {
			t.Fatal("not a separate session")
		}
		bad := backup + ".broken"
		check(t, os.WriteFile(bad, []byte(`{"format":`), 0600))
		if err := c.call(proto.MethodRestore, proto.BackupFile{Path: bad, Cwd: work}, nil); err == nil {
			return errors.New("accepted truncated backup")
		}
		return nil
	}))
	check(t, s.probe(ctx, func(c client) error {
		for _, id := range []string{pending.ID, restored.ID} {
			x := snapshot(c, id)
			if x.Draft != "recover draft" || x.Session.Mode != "ask" || x.Running || len(x.Approvals) != 0 || len(x.Queued) != 1 || !x.Queued[0].Paused || x.Queued[0].Text != "write queued.txt later" {
				t.Fatalf("unsafe restore: %+v", x)
			}
		}
		return c.call(proto.MethodPrompt, proto.Prompt{SessionID: running.ID, Text: "recovered"}, nil)
	}))
	for _, name := range []string{"blocked.txt", "queued.txt", "busy.json"} {
		if _, err := os.Stat(filepath.Join(work, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(other, "count.txt"))
	check(t, err)
	if string(data) != "once\n" {
		t.Fatalf("write replayed: %q", data)
	}
	t.Log("one approved write, zero replay, paused queue and draft survived restore and restart")
}
