package ogma_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// TestMarathon carries one approved plan through all that a long task meets:
// words from the user on the way, compactions, a stop, the agent killed and
// the whole host gone, beside another session at work. Each part must be done
// once, by the plan's count too, and nothing may be left behind.
func TestMarathon(t *testing.T) {
	const rounds = 12 // the most steps a plan has
	cmd, home := ogmaFixtureEnv(t)
	work, other, db := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "versta.db")
	h := harnessAt(t, work, cmd, home, db)
	open := func(cwd string) string {
		var x proto.Session
		h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: cwd, Mode: "full"}, &x)
		return x.ID
	}
	sid, beside := open(work), open(other)
	progress := func(dir, name string) int {
		b, _ := os.ReadFile(filepath.Join(dir, name+".progress"))
		n, _ := strconv.Atoi(strings.TrimSpace(string(b)))
		return n
	}
	reach := func(n int) {
		t.Helper()
		waitUntil(t, 60*time.Second, fmt.Sprintf("part %d", n), func() bool { return progress(work, "one") >= n })
	}
	var plan proto.Plan
	read := func() proto.Plan {
		t.Helper()
		plan = proto.Plan{}
		h.call(proto.MethodReadPlan, proto.SessionRef{SessionID: sid}, &plan)
		return plan
	}
	act := func(a string) {
		t.Helper()
		h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: plan.ID, Action: a}, nil)
	}
	// paused waits for the turn to be over with its plan kept for later.
	paused := func(ends int, why string) {
		t.Helper()
		waitUntil(t, 20*time.Second, why, func() bool { return h.countEvents(sid, proto.EventTurnEnd) > ends })
		done := progress(work, "one")
		complete := 0
		for _, st := range read().Steps {
			if st.Status == "completed" {
				complete++
			}
		}
		if plan.Complete() || plan.Pause == nil || complete > done || complete < done-1 {
			t.Fatalf("%s: %d parts are done and the plan says %d, paused %+v", why, done, complete, plan.Pause)
		}
	}

	agent := proto.AgentPlan
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Agent: &agent}, nil)
	h.turn(sid, fmt.Sprintf("plan marathon one %d 2", rounds))
	if read(); plan.Approved || len(plan.Steps) != rounds {
		t.Fatalf("proposal %+v", plan)
	}
	act("approve")
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: beside, Text: fmt.Sprintf("marathon two %d 2", rounds)}, nil)

	// A word on the way goes into the turn, which goes on.
	reach(2)
	var set proto.Settings
	h.call(proto.MethodSettings, nil, &set)
	for _, want := range []bool{true, false} {
		set.PreventSleep = want
		h.call(proto.MethodSetSettings, set, nil)
		if h.srv.ActivitySnapshot(t.Context()).KeepAwake != want {
			t.Errorf("at work, with sleep prevented %v, it is not so", want)
		}
	}
	ends := h.countEvents(sid, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "keep the names short", Steer: true}, nil)
	reach(4)
	if h.countEvents(sid, proto.EventTurnEnd) != ends {
		t.Fatal("what was said on the way ended the turn")
	}

	// Stopped by the user, who says to go on.
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	paused(ends, "the stop")
	act("resume")

	// The agent dies.
	reach(7)
	ends = h.countEvents(sid, proto.EventTurnEnd)
	if err := syscall.Kill(h.srv.AgentPID(), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	paused(ends, "the crash")
	act("resume")
	reach(10)

	// The host goes, and is opened again on the same data.
	pid := h.srv.AgentPID()
	h.cancel()
	_ = h.cw.Close()
	_ = h.srv.Close()
	_ = h.st.Close()
	waitUntil(t, 10*time.Second, "the old Ogma to exit", func() bool { return syscall.Kill(pid, 0) != nil })
	h = harnessAt(t, work, cmd, home, db)
	if read(); !plan.Approved || plan.Complete() || plan.Pause == nil {
		t.Fatalf("after the restart the plan is %+v", plan)
	}
	act("resume")
	reach(rounds)
	waitUntil(t, 20*time.Second, "the last turn to end", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
	if read(); !plan.Complete() || plan.Pause != nil {
		t.Errorf("all parts are done and the plan is %+v", plan)
	}

	// The other session was cut off by the crash; it takes a word to go on.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: beside, Text: "go on"}, nil)
	waitUntil(t, 60*time.Second, "the session beside", func() bool { return progress(other, "two") == rounds })
	waitUntil(t, 20*time.Second, "its end", func() bool { return h.countEvents(beside, proto.EventTurnEnd) > 0 })

	var want strings.Builder
	for k := 1; k <= rounds; k++ {
		fmt.Fprintf(&want, "round %d\n", k)
		holds(t, filepath.Join(work, fmt.Sprintf("one-%d.txt", k)), fmt.Sprintf("part %d\nvalue = %d\n", k, k))
	}
	holds(t, filepath.Join(work, "one.log"), want.String())
	holds(t, filepath.Join(other, "two.log"), want.String())
	for _, id := range []string{sid, beside} {
		calls, open := h.toolCalls(id)
		if len(open) != 0 {
			t.Errorf("%d calls without a result", len(open))
		}
		starts, _ := h.st.Events(t.Context(), id, 0, 0, proto.EventTurnStart)
		over, _ := h.st.Events(t.Context(), id, 0, 0, proto.EventTurnEnd)
		if len(starts) != len(over) {
			t.Errorf("%d turns began and %d ended", len(starts), len(over))
		}
		t.Logf("%d calls, %d turns", calls, len(starts))
	}
	log, _ := h.st.Events(t.Context(), sid, 0, 0, proto.EventMessage)
	said := 0
	for _, e := range log {
		var m proto.Message
		_ = json.Unmarshal(e.Data, &m)
		if m.Role == proto.User {
			for _, p := range m.Parts {
				if strings.Contains(p.Text, "keep the names short") {
					said++
				}
			}
		}
	}
	if said != 1 {
		t.Errorf("what was said on the way is kept %d times", said)
	}
}
