//go:build darwin && versta_a6

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
	"github.com/shqingda/versta/view"
)

// AppKit must run on the initial thread. This child owns no windows and
// dispatches only its own menu item, without synthesizing keyboard events.
func TestMain(m *testing.M) {
	if os.Getenv("A6_MENU") != "1" {
		os.Exit(m.Run())
	}
	root := os.Getenv("VERSTA_DEMO")
	if !offlineDemo(root) || !readDaemonModePref(root).Enabled {
		log.Fatal("expected offline background mode")
	}
	mygo.Use(updater.New(updater.Options{DisableAutomaticChecks: true}))
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	mygo.App.WhenReady(func() {
		s := view.NewStore(root, nil, func(view.Patch) {})
		s.SetCurrentDaemonMode(true)
		desktopStore, daemonDemo = s, root
		v := view.NewService(s)
		mygo.App.SetMenu(menu(v))
		installQuitBlocker(nil, s, true)
		tray := setupDaemonTray(nil, s, func(string) {})
		if tray == nil {
			log.Fatal("no tray")
		}
		ctx, cancel := context.WithCancel(context.Background())
		go s.Serve(ctx, &daemon.SocketKernel{SocketPath: daemonSocketPath(root), Version: daemonVersion(root)})
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { s.CloseTerminals(); cancel(); fmt.Println("A6 will quit") })
		go func() {
			deadline := time.Now().Add(8 * time.Second)
			for {
				e := s.ExitState()
				if e.Running > 0 && e.Waiting > 0 {
					fmt.Println("A6 tray", exitReasons(e))
					break
				}
				if time.Now().After(deadline) {
					log.Fatalf("missing tray state: %+v", e)
				}
				time.Sleep(50 * time.Millisecond)
			}
			time.Sleep(2200 * time.Millisecond)
			mygo.RunOnMain(func() {
				if !tray.Visible() || tray.Bounds().Width <= 0 {
					log.Fatal("tray not visible")
				}
				fmt.Println("tray visible", tray.Visible(), "bounds", tray.Bounds())
				app := class("NSApplication").Send(sel("sharedApplication"))
				// Only inspect the accessory process's own status button.
				windows := app.Send(sel("windows"))
				var badge string
				for i := range objc.Send[uint](windows, sel("count")) {
					window := windows.Send(sel("objectAtIndex:"), i)
					eachView(window.Send(sel("contentView")), func(v objc.ID) {
						if objc.Send[bool](v, sel("isKindOfClass:"), class("NSStatusBarButton")) {
							badge = goString(v.Send(sel("title")))
						}
					})
				}
				if badge != "2" {
					log.Fatalf("expected tray count 2, got %q", badge)
				}
				fmt.Println("A6 tray count", badge)
				sub := app.Send(sel("mainMenu")).Send(sel("itemAtIndex:"), 0).Send(sel("submenu"))
				for i := 0; i < int(sub.Send(sel("numberOfItems"))); i++ {
					it := sub.Send(sel("itemAtIndex:"), i)
					if goString(it.Send(sel("keyEquivalent"))) == "q" && objc.Send[uint](it, sel("keyEquivalentModifierMask")) == 1<<20 {
						fmt.Println("A6 Cmd+Q", goString(it.Send(sel("title"))))
						sub.Send(sel("performActionForItemAtIndex:"), i)
						return
					}
				}
				log.Fatal("missing Cmd+Q")
			})
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

func TestA6Packaged(t *testing.T) {
	root, bin := os.Getenv("VERSTA_DEMO"), os.Getenv("A6_BINARY")
	if bin == "" {
		t.Skip("run scripts/verify-a6.sh")
	}
	if !offlineDemo(root) || !strings.HasPrefix(root, "/tmp/versta-a6.") || !strings.HasPrefix(daemonVersion(root), previewVersion) {
		t.Fatal("isolation missing")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	dir, sock, version := dataDir(root), daemonSocketPath(root), daemonVersion(root)
	check(os.MkdirAll(dir, 0700))
	check(os.WriteFile(filepath.Join(dir, "daemon-mode.json"), []byte(`{"enabled":true,"idleMinutes":-1}`), 0600))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	command := func(arg string) *exec.Cmd { c := exec.CommandContext(ctx, bin, arg); c.Dir = root; return c }
	// A sibling process must survive all daemon shutdowns.
	witness := exec.CommandContext(ctx, "/bin/sleep", "60")
	check(witness.Start())
	witnessDone := make(chan error, 1)
	go func() { witnessDone <- witness.Wait() }()
	defer func() { _ = witness.Process.Kill(); <-witnessDone }()
	cmd := command("--daemon")
	cmd.Stderr = os.Stderr
	check(cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	defer func() {
		select {
		case <-done:
			return
		default:
		}
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}()
	wait := func(ok func() bool) {
		t.Helper()
		for end := time.Now().Add(8 * time.Second); time.Now().Before(end); time.Sleep(40 * time.Millisecond) {
			if ok() {
				return
			}
		}
		t.Fatal("timeout")
	}
	var st *daemon.StatusSnapshot
	wait(func() bool { var err error; st, err = daemon.RequestStatus(ctx, sock, version); return err == nil })
	if st.PID != cmd.Process.Pid || st.InstanceID == "" || st.IdleTimeoutSec != 0 {
		t.Fatal(st)
	}
	id := st.InstanceID
	t.Log("daemon", st.PID, id)
	conn := func() net.Conn {
		c, err := net.DialTimeout("unix", sock, time.Second)
		check(err)
		t.Cleanup(func() { c.Close() })
		check(c.SetDeadline(time.Now().Add(15 * time.Second)))
		return c
	}
	connect := func() (net.Conn, func(string, any, any)) {
		c := conn()
		enc, dec := json.NewEncoder(c), json.NewDecoder(c)
		check(enc.Encode(daemon.Handshake{Version: version, Protocol: proto.Version, Role: "desktop"}))
		var reply daemon.HandshakeReply
		check(dec.Decode(&reply))
		if !reply.OK || reply.InstanceID != id {
			t.Fatal(reply)
		}
		var ready proto.Frame
		check(dec.Decode(&ready))
		if ready.Type != proto.FrameReady {
			t.Fatal(ready)
		}
		return c, func(method string, p, out any) {
			t.Helper()
			b, err := json.Marshal(p)
			check(err)
			key := fmt.Sprint(time.Now().UnixNano())
			check(enc.Encode(proto.Command{ID: key, Method: method, Params: b}))
			for {
				var f proto.Frame
				check(dec.Decode(&f))
				if f.ID != key || f.Type != proto.FrameResponse {
					continue
				}
				if f.Error != nil {
					t.Fatal(method, f.Error)
				}
				if out != nil {
					check(json.Unmarshal(f.Result, out))
				}
				return
			}
		}
	}
	c, call := connect()
	start := func(name, prompt string) string {
		cwd := filepath.Join(root, name)
		check(os.Mkdir(cwd, 0700))
		var x proto.Session
		call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: cwd, Mode: "ask"}, &x)
		call(proto.MethodPrompt, proto.Prompt{SessionID: x.ID, Text: prompt}, nil)
		return x.ID
	}
	run := start("running", "slow")
	pending := start("waiting", "write a.txt wait")
	attach := func(name string, create bool) (*daemon.TerminalClient, *daemon.RemoteShell) {
		client := &daemon.TerminalClient{SocketPath: sock, Version: version, ClientID: name}
		sh, created, err := client.Attach("a6#1", root, "/bin/sh")
		check(err)
		if create != created {
			t.Fatal("unexpected shell creation", created)
		}
		return client, sh
	}
	first, sh := attach("first", true)
	check(sh.Write("echo $$ > shell.pid; printf 'scroll%s\\n' back; sleep 90 & echo $! > job.pid; wait\n"))
	status := func() *daemon.StatusSnapshot {
		v, err := daemon.RequestStatus(ctx, sock, version)
		check(err)
		if v.InstanceID != id {
			t.Fatal("instance changed")
		}
		return v
	}
	wait(func() bool {
		st = status()
		return st.RunningTasks > 0 && st.PendingApprovals > 0 && st.AliveTerminals > 0 && len(st.ManagedPIDs) > 0
	})
	var original proto.Snapshot
	call(proto.MethodSessionGet, proto.SessionRef{SessionID: pending}, &original)
	if len(original.Approvals) != 1 || original.Approvals[0].ID == "" {
		t.Fatal("missing approval")
	}
	t.Logf("before disconnect %+v", st)
	pids := append([]int{}, st.ManagedPIDs...)
	for _, name := range []string{"shell.pid", "job.pid"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		check(err)
		var pid int
		_, err = fmt.Sscan(string(data), &pid)
		check(err)
		if pid <= 1 {
			t.Fatal(pid)
		}
		check(syscall.Kill(pid, 0))
		pids = append(pids, pid)
	}
	first.Close()
	c.Close()
	wait(func() bool { return status().ActiveClients == 0 })
	child := exec.CommandContext(ctx, os.Args[0])
	child.Dir = root
	child.Env = append(os.Environ(), "A6_MENU=1")
	out, err := child.CombinedOutput()
	t.Log(string(out))
	check(err)
	if !strings.Contains(string(out), "A6 Cmd+Q") || !strings.Contains(string(out), "A6 will quit") {
		t.Fatal("quit callback skipped")
	}
	wait(func() bool { return status().ActiveClients == 0 })
	time.Sleep(2200 * time.Millisecond)
	t.Logf("after Cmd+Q %+v", status())
	c, call = connect()
	for _, sid := range []string{run, pending} {
		var snap proto.Snapshot
		call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
		if sid == run && !snap.Running || sid == pending && (len(snap.Approvals) != 1 || snap.Approvals[0].ID != original.Approvals[0].ID) {
			t.Fatal(snap)
		}
	}
	second, again := attach("second", false)
	data, _, _, _, _ := again.ReadSized(0)
	raw, err := base64.StdEncoding.DecodeString(data)
	check(err)
	if !strings.Contains(string(raw), "scrollback") || !again.Busy() {
		t.Fatal(string(raw))
	}
	check(again.Resize(100, 32))
	second.Close()
	c.Close()
	out, err = command("--daemon-status").Output()
	check(err)
	var info daemon.StatusSnapshot
	check(json.Unmarshal(out, &info))
	if info.InstanceID != id {
		t.Fatal(info)
	}
	before := time.Now()
	out, err = command("--quit-daemon").CombinedOutput()
	if err != nil {
		t.Fatalf("quit %v %s", err, out)
	}
	check(<-done)
	for _, pid := range append(pids, info.PID) {
		if syscall.Kill(pid, 0) != syscall.ESRCH {
			t.Fatalf("survivor %d", pid)
		}
	}
	if _, err := os.Stat(sock); !os.IsNotExist(err) {
		t.Fatal("socket remains")
	}
	lock, err := store.LockRuntime(filepath.Join(dir, "versta.db"))
	check(err)
	lock.Close()
	t.Log("reaped", pids, info.PID, "in", time.Since(before))
	// Reuse the database and socket path. A status query must neither start
	// another background process nor keep an idle one running.
	for i := 0; i < 21; i++ {
		func() {
			if command("--daemon-status").Run() == nil {
				t.Fatal("unexpected relaunch")
			}
			next := command("--daemon")
			check(next.Start())
			exited := make(chan error, 1)
			go func() { exited <- next.Wait(); close(exited) }()
			defer func() {
				select {
				case <-exited:
				default:
					_ = next.Process.Signal(syscall.SIGTERM)
					<-exited
				}
			}()
			wait(func() bool { var err error; st, err = daemon.RequestStatus(ctx, sock, version); return err == nil })
			if st.InstanceID == id || st.PID != next.Process.Pid {
				t.Fatal(st)
			}
			id = st.InstanceID
			if i == 0 {
				// An enabled schedule alone keeps the daemon alive without a desktop.
				// Remove it before it can run, then check the immediate idle exit.
				client, rpc := connect()
				var a proto.Automation
				rpc(proto.MethodAutomationUpsert, proto.Automation{Name: "A6 idle guard", Cwd: root, Schedule: "@every 24h", Enabled: true, ScheduleApproved: true, Mode: "ask", Prompt: "offline fixture"}, &a)
				if !a.Enabled || a.ID == "" {
					t.Fatal(a)
				}
				client.Close()
				wait(func() bool {
					v := status()
					return v.ActiveClients == 0 && v.EnabledAutomations == 1 && len(v.ExitBlockers) == 1
				})
				time.Sleep(2200 * time.Millisecond)
				if status().EnabledAutomations != 1 {
					t.Fatal("missing schedule")
				}
				t.Log("automation alone prevented idle exit")
				client, rpc = connect()
				rpc(proto.MethodAutomationDelete, proto.AutomationID{ID: a.ID}, nil)
				client.Close()
			} else {
				if msg, err := command("--quit-daemon").CombinedOutput(); err != nil {
					t.Fatalf("cycle %d: %v %s", i, err, msg)
				}
			}
			select {
			case err := <-exited:
				check(err)
			case <-time.After(6 * time.Second):
				t.Fatal("idle exit timed out", st)
			}
			if _, err := os.Stat(sock); !os.IsNotExist(err) {
				t.Fatal("socket remains")
			}
			lock, err := store.LockRuntime(filepath.Join(dir, "versta.db"))
			check(err)
			lock.Close()
			check(syscall.Kill(witness.Process.Pid, 0))
			t.Log("restart", i, "pid", st.PID, "idle exit", i == 0)
		}()
	}
}
