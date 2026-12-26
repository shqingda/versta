package ogma_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

func (h *rpcHarness) jobs(id string) []proto.Job {
	var list []proto.Session
	h.call(proto.MethodSessionList, nil, &list)
	for _, x := range list {
		if x.ID == id {
			return x.Jobs
		}
	}
	return nil
}

// A command left in the background outlives the idle limit, is told of, and
// can be stopped; Ogma goes once it has ended.
func TestBackgroundCommandOutlivesIdle(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"), func(o *ogma.Options) { o.IdleTimeout = 400 * time.Millisecond })
	x := h.session(work)
	full := "full"
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: x.ID, Mode: &full}, nil)
	h.turn(x.ID, `call terminal_start {"command":"echo ready; exec sleep 60"}`)
	jobs := h.jobs(x.ID)
	if len(jobs) != 1 || !jobs[0].Running() || jobs[0].Command != "echo ready; exec sleep 60" {
		t.Fatalf("%+v", jobs)
	}
	pid := h.srv.AgentPID()
	time.Sleep(1200 * time.Millisecond)
	if got := h.srv.AgentPID(); got != pid || pid == 0 {
		t.Fatalf("Ogma went with a command running: pid %d, then %d", pid, got)
	}
	if n := h.srv.ActivitySnapshot(t.Context()).Jobs; n != 1 {
		t.Errorf("%d jobs", n)
	}
	h.call(proto.MethodJobStop, proto.JobRef{SessionID: x.ID, ID: jobs[0].ID}, nil)
	waitUntil(t, 10*time.Second, "the command to end", func() bool {
		ev, ok := h.lastEvent(x.ID, proto.EventJobs)
		var now []proto.Job
		return ok && json.Unmarshal(ev.Data, &now) == nil && len(now) == 1 && !now[0].Running()
	})
	waitUntil(t, 10*time.Second, "Ogma to go", func() bool { return h.srv.AgentPID() == 0 })
}

// An edit that needs the user's word says where in the file each change is.
func TestEditApprovalLocatesChanges(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	if err := os.MkdirAll(filepath.Join(work, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".git", "config"), []byte("one\ntwo\nthree\nfour\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	x := h.session(work)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: x.ID, Text: `call edit_file {"path":".git/config","edits":[{"oldText":"two","newText":"2"},{"oldText":"four","newText":"4"}]}`}, nil)
	var ap proto.Approval
	waitUntil(t, 20*time.Second, "the request", func() bool {
		ev, ok := h.lastEvent(x.ID, proto.EventApprovalRequest)
		return ok && json.Unmarshal(ev.Data, &ap) == nil
	})
	var args struct{ Edits []struct{ Line int } }
	if err := json.Unmarshal(ap.Args, &args); err != nil || len(args.Edits) != 2 || args.Edits[0].Line != 2 || args.Edits[1].Line != 4 {
		t.Errorf("%s", ap.Args)
	}
	if ap.Reason != "" {
		t.Errorf("reason %q", ap.Reason)
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: x.ID}, nil)
}

// A compaction moves the conversation to another Ogma session; a command
// left in the background goes along, and can still be stopped.
func TestBackgroundCommandOutlivesCompaction(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	sid := h.full(work)
	h.turn(sid, script(call("terminal_start", args{"command": "echo ready; exec sleep 60"}), "up"))
	before := h.jobs(sid)
	ends := h.countEvents(sid, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Compact: true}, nil)
	waitUntil(t, 10*time.Second, "the compaction", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > ends })
	time.Sleep(300 * time.Millisecond) // the old session is closed in its own time
	jobs := h.jobs(sid)
	if len(before) != 1 || len(jobs) != 1 || jobs[0].ID != before[0].ID || !jobs[0].Running() {
		t.Fatalf("before %+v\nafter %+v", before, jobs)
	}
	h.call(proto.MethodJobStop, proto.JobRef{SessionID: sid, ID: jobs[0].ID}, nil)
	waitUntil(t, 10*time.Second, "the command to end", func() bool {
		jobs := h.jobs(sid)
		return len(jobs) == 1 && !jobs[0].Running()
	})
}
