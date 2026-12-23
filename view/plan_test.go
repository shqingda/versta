package view

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func TestPlanProgressAndTranscript(t *testing.T) {
	s := composing(t)
	var p proto.Plan
	if err := json.Unmarshal([]byte(`{"id":"p","approved":true,"title":"Review","steps":[
		{"text":"One","status":"completed","note":"step note","evidence":{"tools":[{"callId":"c1","name":"shell","status":"failed","preview":"command output"}]}},
		{"text":"Two","status":"in_progress"}, {"text":"Three","status":"pending"}],
		"unassigned":{"observed":2},"validation":"verify"}`), &p); err != nil {
		t.Fatal(err)
	}
	s.c.Plan = &p
	project := func() View {
		v := View{Items: []Item{{ID: "t:c1", Kind: ItemToolCall, Parent: "work:1"}, {ID: "e2", Kind: ItemAgentMessage, Text: "final reply"}}}
		s.projectPlan(&v)
		return v
	}

	v := project()
	task := v.Composer.Task
	if task == nil || !task.Paused || task.Stage != string(proto.PlanStagePaused) || task.Action != "resume" || len(task.Rows) != 3 || task.Rows[2].Target != "" {
		t.Fatalf("progress: %+v", task)
	}
	if row := v.Items[1]; row.ID != task.Rows[0].Target || row.Parent != "" || row.Kind != ItemPlanOutput || !strings.Contains(row.Detail, "command output") || !strings.Contains(row.Detail, "step note") {
		t.Fatalf("output: %+v", row)
	}
	if !strings.Contains(v.Items[len(v.Items)-1].Detail, locales.TaskTurnEnded()) {
		t.Fatal("a failed command is not a stop reason")
	}
	s.c.PlanStop = "known reason"
	v = project()
	if !strings.Contains(v.Items[len(v.Items)-1].Detail, s.c.PlanStop) || !strings.Contains(v.Composer.Task.Summary, s.c.PlanStop) {
		t.Fatalf("lost reason: summary=%q note=%q", v.Composer.Task.Summary, v.Items[len(v.Items)-1].Detail)
	}
	s.c.Busy = true
	if task := project().Composer.Task; task.Paused || task.Stage != string(proto.PlanStageExecuting) || task.Action != "pause" {
		t.Fatalf("executing: %+v", task)
	}

	// Under strict acceptance, all steps completed by executor without verified
	// checks & independent review MUST stay blocked with rework (NEVER auto-accepted).
	s.c.Busy = false
	for i := range p.Steps {
		p.Steps[i].Status = "completed"
	}
	if task := project().Composer.Task; task.Paused || task.Accepted || task.Stage != string(proto.PlanStageBlocked) || task.Action != "rework" {
		t.Fatalf("expected strict blocked stage when unverified, got %+v", task)
	}

	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	service := NewService(s)
	if service.JumpToPlanStep("old", 1) == nil {
		t.Fatal("stale plan step accepted")
	}
	if err := service.JumpToPlanStep("p", 1); err != nil || s.jump.target != task.Rows[0].Target {
		t.Fatalf("jump step: %+v, %v", s.jump, err)
	}
	if service.JumpToPlanItem("old", "plan-checks:p") == nil {
		t.Fatal("stale plan item accepted")
	}
	if service.JumpToPlanItem("p", "plan-checks:other") == nil {
		t.Fatal("cross-plan target accepted")
	}
	if err := service.JumpToPlanItem("p", "plan-checks:p"); err != nil || s.jump.target != "plan-checks:p" {
		t.Fatalf("jump item: %+v, %v", s.jump, err)
	}
}

func TestPlanStrictAcceptanceStagesAndCollapsedSummary(t *testing.T) {
	s := composing(t)
	exitZero := 0
	exitOne := 1

	// 1. Paused with durable PlanPause (unknown reason & explicit step).
	s.c.Plan = &proto.Plan{
		ID:       "p1",
		Title:    "Release Gate",
		Approved: true,
		Steps: []proto.PlanStep{
			{Text: "Edit code", Status: "completed"},
			{Text: "Run tests", Status: "in_progress"},
		},
		Pause: &proto.PlanPause{Kind: "unknown", StepIndex: 2, StepText: "Run tests"},
		Acceptance: proto.PlanAcceptance{
			Stage: proto.PlanStagePaused,
		},
	}
	var v View
	s.projectPlan(&v)
	if v.Composer.Task.Stage != string(proto.PlanStagePaused) || !strings.Contains(v.Composer.Task.Summary, locales.PauseReasonUnknown()) || !strings.Contains(v.Composer.Task.Summary, "2") {
		t.Fatalf("paused summary: %+v", v.Composer.Task)
	}

	// 2. Blocked with failed check and CanVerify: rework + verify, ZERO accept/waive actions.
	s.c.Plan = &proto.Plan{
		ID:       "p1",
		Title:    "Release Gate",
		Approved: true,
		Steps:    []proto.PlanStep{{Text: "Edit", Status: "completed"}},
		Acceptance: proto.PlanAcceptance{
			Stage:             proto.PlanStageBlocked,
			VerificationState: "blocked",
			Checks: []proto.PlanCheck{
				{ID: "unit", Title: "go test ./...", Required: true, Phase: "verification", Status: proto.CheckFailed, ExitCode: &exitOne, Reason: "TestFoo failed"},
			},
			Blockers:  []proto.PlanBlocker{{Code: "check_failed", CheckID: "unit", Detail: "go test ./..."}},
			CanVerify: true,
			CanRework: true,
		},
	}
	v = View{}
	s.projectPlan(&v)
	task := v.Composer.Task
	if task.Stage != string(proto.PlanStageBlocked) || task.Accepted || task.Action != "rework" || task.SecondaryAction != "verify" || task.Tone != ToneBad {
		t.Fatalf("blocked task: %+v", task)
	}
	if len(task.Checks) != 1 || task.Checks[0].Target != "plan-checks:p1" || task.Checks[0].State != string(proto.CheckFailed) {
		t.Fatalf("checks: %+v", task.Checks)
	}
	foundChecks := false
	for _, it := range v.Items {
		if it.ID == "plan-checks:p1" && it.Kind == ItemPlanOutput && strings.Contains(it.Detail, "TestFoo failed") {
			foundChecks = true
		}
	}
	if !foundChecks {
		t.Fatalf("missing plan-checks transcript item: %+v", v.Items)
	}

	// 3. Pending review: review primary action.
	s.c.Plan.Acceptance = proto.PlanAcceptance{
		Stage:             proto.PlanStagePendingReview,
		VerificationState: "passed",
		ReviewState:       "none",
		Checks:            []proto.PlanCheck{{ID: "unit", Title: "go test ./...", Required: true, Phase: "verification", Status: proto.CheckPassed, ExitCode: &exitZero}},
		CanReview:         true,
		CanRework:         true,
	}
	v = View{}
	s.projectPlan(&v)
	if v.Composer.Task.Stage != string(proto.PlanStagePendingReview) || v.Composer.Task.Action != "review" || v.Composer.Task.Accepted {
		t.Fatalf("pending_review: %+v", v.Composer.Task)
	}

	// 4. Pending acceptance: independent review approved -> accept + rework, top-level plan-review item.
	s.c.Plan.Acceptance = proto.PlanAcceptance{
		Stage:             proto.PlanStagePendingAcceptance,
		VerificationState: "passed",
		ReviewState:       "approved",
		Review: &proto.PlanReview{
			ID:                 "rev-1",
			Status:             "approved",
			Summary:            "Verified diff and tests cleanly.",
			ReviewerActorID:    "reviewer:1",
			ReviewerSessionID:  "rev-sess-1",
			ReadOnly:           true,
			IndependentContext: true,
			VerifiedByBackend:  true,
		},
		CanAccept: true,
		CanRework: true,
	}
	v = View{}
	s.projectPlan(&v)
	task = v.Composer.Task
	if task.Stage != string(proto.PlanStagePendingAcceptance) || task.Accepted || task.Action != "accept" || task.SecondaryAction != "rework" || task.Review == nil || task.Review.Target != "plan-review:p1" {
		t.Fatalf("pending_acceptance: %+v", task)
	}
	foundReview := false
	for _, it := range v.Items {
		if it.ID == "plan-review:p1" && it.Kind == ItemPlanOutput && strings.Contains(it.Detail, "Verified diff and tests cleanly.") {
			foundReview = true
		}
	}
	if !foundReview {
		t.Fatalf("missing plan-review transcript item: %+v", v.Items)
	}

	// 5. Accepted: clean green badge, zero mutating buttons.
	s.c.Plan.Accepted = true
	s.c.Plan.Acceptance.Stage = proto.PlanStageAccepted
	s.c.Plan.Acceptance.UserState = "accepted"
	v = View{}
	s.projectPlan(&v)
	task = v.Composer.Task
	if task.Stage != string(proto.PlanStageAccepted) || !task.Accepted || task.Action != "" || task.SecondaryAction != "" || task.Tone != ToneOK {
		t.Fatalf("accepted: %+v", task)
	}
}

func TestPlanEvidenceAttributionOutputStatesAndClipping(t *testing.T) {
	s := composing(t)
	longTerminal := "\x1b[32m" + strings.Repeat("line-中文-🎉\n", 200)
	rawFileContent := "raw\x1b(B\r\bfile content"

	s.c.Entries = []*client.Entry{
		// User-typed !shell with empty CallID MUST NOT collide with unattributed plan tools.
		{Key: 1, Role: client.Tool, Text: "shell", Detail: "secret-user-cmd", Output: "secret-user-output", Done: true, Typed: true, CallID: ""},
		// Genuinely empty command output.
		{Key: 2, Role: client.Tool, Text: "shell", Detail: "true", Output: "", Done: true, CallID: "c-empty"},
		// Long ANSI terminal output that must be cleaned and clipped.
		{Key: 3, Role: client.Tool, Text: "shell", Detail: "go test ./...", Output: longTerminal, Done: true, CallID: "c-long"},
		// Non-terminal read_file whose output must NOT be mutated by terminalText.
		{Key: 4, Role: client.Tool, Text: "read_file", Detail: "notes.txt", Output: rawFileContent, Done: true, CallID: "c-read"},
		// terminal_read tool that must NEVER display as passing Done.
		{Key: 5, Role: client.Tool, Text: "terminal_read", Detail: "pty-1", Output: "\x1b[31mok\x1b[0m", Done: true, CallID: "c-term"},
	}
	exitZero := 0
	s.c.Plan = &proto.Plan{
		ID:       "p2",
		Title:    "Evidence Test",
		Approved: true,
		Steps: []proto.PlanStep{
			{
				Text:   "Check evidence",
				Status: "completed",
				Evidence: proto.Evidence{
					Tools: []proto.EvidenceTool{
						{CallID: "", Name: "shell", Status: "completed", Preview: "unattributed preview"},
						{CallID: "c-empty", Name: "shell", Status: "completed", Attributed: true, CommandKind: "exec", CommandOutcome: "passed", ExitCode: &exitZero, OutputState: "empty"},
						{CallID: "c-long", Name: "shell", Status: "completed", Attributed: true, CommandKind: "exec", CommandOutcome: "unverified", OutputState: "full"},
						{CallID: "c-read", Name: "read_file", Status: "completed", Attributed: true, CommandKind: "read", OutputState: "full"},
						{CallID: "c-term", Name: "terminal_read", Status: "completed", Attributed: true, CommandKind: "terminal_io", CommandOutcome: "unverified", OutputState: "full"},
						{CallID: "c-missing", Name: "shell", Status: "completed", Attributed: true, CommandKind: "exec", CommandOutcome: "unverified", OutputState: "unavailable"},
						{CallID: "c-preview", Name: "terminal_start", Status: "completed", Attributed: true, CommandKind: "terminal_io", CommandOutcome: "unverified", Preview: "started pid 42", OutputState: "preview_only"},
					},
				},
			},
		},
		Acceptance: proto.PlanAcceptance{Stage: proto.PlanStageBlocked},
	}

	var v View
	s.projectPlan(&v)
	if len(v.Items) == 0 {
		t.Fatal("expected plan output item")
	}
	detail := v.Items[0].Detail
	if strings.Contains(detail, "secret-user-cmd") || strings.Contains(detail, "secret-user-output") {
		t.Fatalf("user-typed !shell leaked into empty CallID evidence:\n%s", detail)
	}
	if !strings.Contains(detail, locales.AttributionUnverified()) {
		t.Fatalf("expected AttributionUnverified label:\n%s", detail)
	}
	if !strings.Contains(detail, locales.OutputEmpty()) {
		t.Fatalf("expected OutputEmpty for genuinely empty command output:\n%s", detail)
	}
	if !strings.Contains(detail, locales.OutputUnavailable()) {
		t.Fatalf("expected OutputUnavailable for missing command output:\n%s", detail)
	}
	if !strings.Contains(detail, locales.OutputPreviewOnly()) {
		t.Fatalf("expected OutputPreviewOnly for preview-only output:\n%s", detail)
	}
	if !strings.Contains(detail, locales.OutputTruncated()) {
		t.Fatalf("expected long terminal output to be truncated:\n%s", detail)
	}
	if !strings.Contains(detail, locales.TerminalReadOnly()) || !strings.Contains(detail, locales.TerminalStartedOnly()) {
		t.Fatalf("terminal_read/terminal_start must render honest non-pass labels:\n%s", detail)
	}
	if !strings.Contains(detail, rawFileContent) {
		t.Fatalf("non-terminal read_file output was corrupted by terminalText:\n%s", detail)
	}
}

func TestPlanCommandsFailuresAndWork(t *testing.T) {
	s := composing(t)
	task := func(p proto.Plan) *TaskView {
		t.Helper()
		p.ID, p.Steps = "p1", []proto.PlanStep{{Text: "Edit", Status: "completed"}}
		s.c.Plan = &p
		var v View
		s.projectPlan(&v)
		return v.Composer.Task
	}
	got := task(proto.Plan{Suggested: []string{"go test ./..."}, Acceptance: proto.PlanAcceptance{Stage: proto.PlanStageReviewPlan}})
	if !got.EditCommands || got.Confirmed || !slices.Equal(got.Commands, []string{"go test ./..."}) {
		t.Fatalf("suggested: %+v", got)
	}
	acc := proto.PlanAcceptance{
		Stage: proto.PlanStageBlocked, CanVerify: true,
		Checks: []proto.PlanCheck{{ID: "command-1", Title: "make", Command: "make", Status: proto.CheckPassed, Output: "built"}},
		Blockers: []proto.PlanBlocker{
			{Code: "check_failed", CallID: "c1", Command: "go test"},
			{Code: "check_failed", CheckID: "command-1"},
			{Code: "check_skipped", Command: "go vet"},
		},
	}
	got = task(proto.Plan{Approved: true, Suggested: []string{"other"}, Acceptance: acc})
	if !got.Confirmed || !got.EditCommands || !slices.Equal(got.Commands, []string{"make"}) || len(got.Failures) != 1 || got.Failures[0].CallID != "c1" {
		t.Fatalf("confirmed: %+v", got)
	}
	acc.Running = "verify"
	got = task(proto.Plan{Approved: true, Acceptance: acc})
	if got.Action != "stop" || got.SecondaryAction != "" || got.EditCommands || len(got.Failures) != 0 {
		t.Fatalf("under way: %+v", got)
	}
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	if err := NewService(s).ConfirmPlanCommands("p1", "accept", "make"); err == nil {
		t.Fatal("commands may only come with approve and verify")
	}
}
