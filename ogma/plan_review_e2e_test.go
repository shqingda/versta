package ogma_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// A plan goes all the way with real commands and a second Ogma reviewing it.
func TestPlanVerifiedAndReviewed(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs the macOS sandbox")
	}
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"), func(o *ogma.Options) {
		o.PlanCheckRunner, o.ReviewPlans = &ogma.CommandRunner{}, true
	})
	sid := h.session(work).ID
	agent := proto.AgentPlan
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Agent: &agent}, nil)
	h.turn(sid, "plan demo")
	read := func() (p proto.Plan) {
		t.Helper()
		h.call(proto.MethodReadPlan, proto.SessionRef{SessionID: sid}, &p)
		return p
	}
	act := func(a proto.PlanAction) *proto.Error {
		t.Helper()
		p := read()
		a.SessionID, a.PlanID, a.ExpectedBinding = sid, p.ID, p.Binding.Digest
		if p.Acceptance.Review != nil {
			a.ExpectedReviewID = p.Acceptance.Review.ID
		}
		_, err := h.try(proto.MethodPlanAction, a, nil)
		return err
	}
	must := func(a proto.PlanAction) {
		t.Helper()
		if err := act(a); err != nil {
			t.Fatalf("%s: %+v", a.Action, err)
		}
	}
	must(proto.PlanAction{Action: "approve", Commands: []string{`grep -q done demo.txt`}})
	waitUntil(t, 10*time.Second, "step in progress", func() bool { return h.countEvents(sid, proto.EventPlanChanged) >= 2 })
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 10*time.Second, "paused turn", func() bool { return h.countEvents(sid, proto.EventTurnEnd) >= 2 })
	must(proto.PlanAction{Action: "resume"})
	waitUntil(t, 10*time.Second, "write approval", func() bool { return h.countEvents(sid, proto.EventApprovalRequest) > 0 })
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sid, ApprovalID: h.asked(sid).ID, Allow: true}, nil)
	waitUntil(t, 10*time.Second, "completed steps", func() bool { return h.countEvents(sid, proto.EventTurnEnd) >= 3 })

	if p := read(); len(p.Acceptance.Checks) != 1 || p.Acceptance.Checks[0].Status != proto.CheckUnrun || p.Acceptance.CanReview {
		t.Fatalf("before verification: %+v", p.Acceptance)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, "demo.txt"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stage := func(want proto.PlanStage) proto.Plan {
		t.Helper()
		p := read()
		if p.Acceptance.Stage != want {
			t.Fatalf("stage %s, want %s: %+v", p.Acceptance.Stage, want, p.Acceptance)
		}
		return p
	}

	// A failing command blocks.
	write("nothing")
	must(proto.PlanAction{Action: "verify"})
	if p := stage(proto.PlanStageBlocked); p.Acceptance.Checks[0].Status != proto.CheckFailed || act(proto.PlanAction{Action: "review"}) == nil {
		t.Fatalf("failed check: %+v", p.Acceptance)
	}

	// The reviewer asks for changes; one without a verdict does not pass.
	write("wrong")
	must(proto.PlanAction{Action: "verify", Commands: []string{"test -s demo.txt"}})
	stage(proto.PlanStagePendingReview)
	must(proto.PlanAction{Action: "review"})
	if p := stage(proto.PlanStageBlocked); p.Acceptance.ReviewState != "changes_requested" || len(p.Acceptance.Review.Findings) != 1 {
		t.Fatalf("changes: %+v", p.Acceptance)
	}
	write("vague")
	must(proto.PlanAction{Action: "verify"})
	if err := act(proto.PlanAction{Action: "review"}); err == nil || !strings.Contains(err.Message, "no verdict") {
		t.Fatalf("no verdict: %+v", err)
	}
	stage(proto.PlanStageBlocked)

	// A review under way shows as such, and stops.
	write("wait")
	must(proto.PlanAction{Action: "verify"})
	p := stage(proto.PlanStagePendingReview)
	ended := make(chan *proto.Error, 1)
	go func() {
		_, err := h.try(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "review", ExpectedBinding: p.Binding.Digest}, nil)
		ended <- err
	}()
	waitUntil(t, 10*time.Second, "review under way", func() bool { return read().Acceptance.Running == "review" })
	if act(proto.PlanAction{Action: "accept"}) == nil {
		t.Fatal("accepted during a review")
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("stopped review: %+v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("review did not stop")
	}
	if p := stage(proto.PlanStagePendingReview); p.Acceptance.Running != "" {
		t.Fatalf("still running: %+v", p.Acceptance)
	}

	// All the way, and back when a file changes.
	write("done")
	must(proto.PlanAction{Action: "verify"})
	must(proto.PlanAction{Action: "review"})
	p = stage(proto.PlanStagePendingAcceptance)
	if r := p.Acceptance.Review; r.ReviewerSessionID == "" || r.ReviewerSessionID == r.ExecutorSessionID || !r.ReadOnly {
		t.Fatalf("review: %+v", r)
	}
	if _, err := os.Stat(filepath.Join(work, "reviewer-was-here.txt")); err == nil {
		t.Fatal("the reviewer wrote a file")
	}
	write("done, then changed")
	if act(proto.PlanAction{Action: "accept"}) == nil {
		t.Fatal("accepted a version that was not verified")
	}
	write("done")
	must(proto.PlanAction{Action: "accept"})
	if p := stage(proto.PlanStageAccepted); !p.Accepted {
		t.Fatalf("accepted: %+v", p)
	}
}
