package ogma

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func intPtr(v int) *int    { return &v }
func boolPtr(v bool) *bool { return &v }

func openPlanTestStore(t *testing.T, work string) (*store.Store, string) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	sid := "sess-1"
	if err := st.CreateSession(context.Background(), store.Session{ID: sid, Cwd: work}); err != nil {
		t.Fatal(err)
	}
	return st, sid
}

func appendToolEvent(t *testing.T, st *store.Store, sid string, call proto.ToolCall, res *proto.ToolResult) {
	t.Helper()
	ctx := context.Background()
	if _, err := st.Append(ctx, sid, proto.EventMessage, proto.Message{
		Role:  proto.Assistant,
		Parts: []proto.Part{{ToolCall: &call}},
	}); err != nil {
		t.Fatal(err)
	}
	if res != nil {
		if _, err := st.Append(ctx, sid, proto.EventMessage, proto.Message{
			Role:  proto.User,
			Parts: []proto.Part{{ToolResult: res}},
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func makeSevenStepCompletedPlan(id string) proto.Plan {
	steps := make([]proto.PlanStep, 7)
	for i := range steps {
		steps[i] = proto.PlanStep{
			Text:   "Step " + string(rune('1'+i)),
			Status: "completed",
		}
	}
	return proto.Plan{
		ID:         id,
		Title:      "Seven step plan",
		Validation: "go test ./...",
		Approved:   true,
		Steps:      steps,
	}
}

func TestStrictPlanAcceptanceMatrix(t *testing.T) {
	ctx := context.Background()

	// Scenario 1: No Auto-Acceptance — all 7 steps self-reported completed MUST stay blocked, Accepted==false.
	t.Run("1_no_auto_acceptance_seven_steps", func(t *testing.T) {
		work := t.TempDir()
		if err := os.WriteFile(filepath.Join(work, "a.go"), []byte("package a\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		st, sid := openPlanTestStore(t, work)
		srv := New(Options{Store: st})
		plan := makeSevenStepCompletedPlan("plan-7")
		if !plan.Complete() {
			t.Fatal("expected Plan.Complete() == true")
		}
		corr, err := srv.corroborateEvidence(ctx, sid, &plan)
		if err != nil {
			t.Fatal(err)
		}
		wsHash, err := host.WorkspaceFingerprint(ctx, work)
		if err != nil {
			t.Fatal(err)
		}
		_, _, acc := evaluateAcceptance(acceptanceEvalInput{
			SessionID:     sid,
			Plan:          plan,
			WorkspaceHash: wsHash,
			Corroborated:  corr,
		})
		if acc.Stage != proto.PlanStageBlocked {
			t.Fatalf("stage = %s, want %s", acc.Stage, proto.PlanStageBlocked)
		}
		if acc.Stage == proto.PlanStageAccepted || acc.CanAccept || acc.CanReview {
			t.Fatalf("7 self-reported steps must never auto-accept or skip verification: %+v", acc)
		}
		if !hasBlockerCode(acc.Blockers, "check_unrun") {
			t.Fatalf("expected check_unrun blocker, got %+v", acc.Blockers)
		}
	})

	t.Run("missing or terminal evidence cannot pass", func(t *testing.T) {
		plan := makeSevenStepCompletedPlan("p")
		ph := computePlanHash(plan)
		st := store.PlanStateRecord{PlanID: plan.ID, PlanHash: ph, Checks: []proto.PlanCheck{{ID: "check", EvidenceCallID: "c", Phase: "verification", Required: true, Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full", PlanHash: ph, WorkspaceHash: "w"}}}
		for _, name := range []string{"", "terminal_read"} {
			corr := map[string]corroboratedCall{}
			if name != "" {
				corr["c"] = corroboratedCall{Call: proto.ToolCall{ID: "c", Name: name}, HasResult: true, Result: proto.ToolResult{CallID: "c", Name: name, ExitCode: intPtr(0)}}
			}
			if _, _, state := evaluateChecks(plan, st, ph, "w", corr); state == "passed" {
				t.Fatal("unverified evidence accepted")
			}
		}
	})
	// Scenario 2: Failed shell check (not superseded repro) blocks review and accept.
	t.Run("2_failed_shell_check_blocks", func(t *testing.T) {
		work := t.TempDir()
		st, sid := openPlanTestStore(t, work)
		srv := New(Options{Store: st})
		appendToolEvent(t, st, sid,
			proto.ToolCall{ID: "c-fail", Name: "shell", Args: []byte(`{"command":"go test ./..."}`)},
			&proto.ToolResult{CallID: "c-fail", Name: "shell", Content: "FAIL", IsError: true, ExitCode: intPtr(1)},
		)
		plan := makeSevenStepCompletedPlan("plan-2")
		plan.Steps[0].Evidence.Tools = []proto.EvidenceTool{{CallID: "c-fail", Name: "shell", Status: "failed", Preview: "FAIL"}}
		corr, err := srv.corroborateEvidence(ctx, sid, &plan)
		if err != nil {
			t.Fatal(err)
		}
		wsHash, _ := host.WorkspaceFingerprint(ctx, work)
		planHash := computePlanHash(plan)
		state := store.PlanStateRecord{
			PlanID: plan.ID,
			Checks: []proto.PlanCheck{{
				ID: "unit", Title: "unit tests", Required: true, Phase: "verification",
				Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
				PlanHash: planHash, WorkspaceHash: wsHash,
			}},
		}
		_, _, acc := evaluateAcceptance(acceptanceEvalInput{
			SessionID:       sid,
			Plan:            plan,
			WorkspaceHash:   wsHash,
			Corroborated:    corr,
			State:           state,
			ReviewerPresent: true,
		})
		if acc.Stage != proto.PlanStageBlocked || acc.CanReview || acc.CanAccept {
			t.Fatalf("failed shell must block review/accept: %+v", acc)
		}
		if !hasBlockerCode(acc.Blockers, "check_failed") {
			t.Fatalf("expected check_failed blocker, got %+v", acc.Blockers)
		}
	})

	// Scenario 3: Expected-fail repro vs final verification.
	t.Run("3_repro_vs_final_verification", func(t *testing.T) {
		work := t.TempDir()
		st, sid := openPlanTestStore(t, work)
		srv := New(Options{Store: st})
		appendToolEvent(t, st, sid,
			proto.ToolCall{ID: "c-repro", Name: "shell", Args: []byte(`{"command":"go test -run TestBug"}`)},
			&proto.ToolResult{CallID: "c-repro", Name: "shell", Content: "FAIL: reproduced bug", IsError: true, ExitCode: intPtr(1)},
		)
		plan := makeSevenStepCompletedPlan("plan-3")
		plan.Steps[0].Evidence.Tools = []proto.EvidenceTool{{CallID: "c-repro", Name: "shell", Status: "failed", Preview: "FAIL"}}
		corr, err := srv.corroborateEvidence(ctx, sid, &plan)
		if err != nil {
			t.Fatal(err)
		}
		wsHash, _ := host.WorkspaceFingerprint(ctx, work)
		planHash := computePlanHash(plan)

		// Repro failure alone still blocks.
		reproOnly := store.PlanStateRecord{
			PlanID: plan.ID,
			Checks: []proto.PlanCheck{{
				ID: "repro", Title: "reproduce bug", Required: true, Phase: "repro",
				Status: proto.CheckFailed, ExitCode: intPtr(1), EvidenceCallID: "c-repro", OutputState: "full",
				PlanHash: planHash, WorkspaceHash: wsHash,
			}},
			CheckHistory: []proto.PlanCheck{{
				ID: "repro", Title: "reproduce bug", Required: false, Phase: "repro",
				Status: proto.CheckFailed, ExitCode: intPtr(1), EvidenceCallID: "c-repro", OutputState: "full",
				PlanHash: planHash, WorkspaceHash: wsHash,
			}},
		}
		_, _, blockedAcc := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: wsHash, Corroborated: corr,
			State: reproOnly, ReviewerPresent: true,
		})
		if blockedAcc.Stage != proto.PlanStageBlocked || blockedAcc.CanReview {
			t.Fatalf("repro failure alone must stay blocked: %+v", blockedAcc)
		}

		// Repro failure in CheckHistory superseded by passing final verification advances to pending_review.
		withVerify := store.PlanStateRecord{
			PlanID: plan.ID,
			Checks: []proto.PlanCheck{{
				ID: "verify", Title: "final go test", Required: true, Phase: "verification",
				Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
				PlanHash: planHash, WorkspaceHash: wsHash,
			}},
			CheckHistory: []proto.PlanCheck{{
				ID: "repro", Title: "reproduce bug", Phase: "repro",
				Status: proto.CheckFailed, ExitCode: intPtr(1), EvidenceCallID: "c-repro", OutputState: "full",
			}},
		}
		_, _, readyAcc := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: wsHash, Corroborated: corr,
			State: withVerify, ReviewerPresent: true,
		})
		if readyAcc.Stage != proto.PlanStagePendingReview || readyAcc.VerificationState != "passed" || !readyAcc.CanReview {
			t.Fatalf("repro + passed verification should reach pending_review, got %+v", readyAcc)
		}
	})

	// Scenario 4: Skipped check / Exit-0 skipped tests block.
	t.Run("4_skipped_tests_block_even_exit_0", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			output  string
			wantSkp bool
		}{
			{"go_skip_line", "--- SKIP: TestFoo (0.00s)\nPASS\n", true},
			{"no_test_files", "?   github.com/x/y [no test files]\n", true},
			{"positive_skipped", "Tests: 5 passed, 1 skipped\n", true},
			{"zero_passed", "Tests: 0 passed\n", true},
			{"plain_skipped", "TestBar skipped due to missing env\n", true},
			{"zero_skipped_passes", "Tests: 10 passed, 0 skipped\n", false},
			{"skipped_colon_zero_passes", "PASS (skipped: 0)\n", false},
		} {
			got, _ := detectSkippedTestOutput(tc.output)
			if got != tc.wantSkp {
				t.Errorf("%s: detectSkippedTestOutput(%q) = %v, want %v", tc.name, tc.output, got, tc.wantSkp)
			}
		}

		work := t.TempDir()
		st, sid := openPlanTestStore(t, work)
		srv := New(Options{Store: st})
		appendToolEvent(t, st, sid,
			proto.ToolCall{ID: "c-skip", Name: "shell", Args: []byte(`{"command":"go test ./..."}`)},
			&proto.ToolResult{CallID: "c-skip", Name: "shell", Content: "--- SKIP: TestImportant (0.00s)\nPASS\n", ExitCode: intPtr(0)},
		)
		plan := makeSevenStepCompletedPlan("plan-4")
		plan.Steps[0].Evidence.Tools = []proto.EvidenceTool{{CallID: "c-skip", Name: "shell", Status: "completed", Preview: "PASS"}}
		corr, _ := srv.corroborateEvidence(ctx, sid, &plan)
		if plan.Steps[0].Evidence.Tools[0].CommandOutcome != "skipped" {
			t.Fatalf("expected skipped outcome, got %+v", plan.Steps[0].Evidence.Tools[0])
		}
		wsHash, _ := host.WorkspaceFingerprint(ctx, work)
		planHash := computePlanHash(plan)

		// Even with SkippedCount > 0 on a check claiming CheckPassed + ExitCode 0, evaluateChecks downgrades & blocks.
		state := store.PlanStateRecord{
			PlanID: plan.ID,
			Checks: []proto.PlanCheck{{
				ID: "verify", Title: "go test", Required: true, Phase: "verification",
				Status: proto.CheckPassed, ExitCode: intPtr(0), SkippedCount: 1, OutputState: "full",
				PlanHash: planHash, WorkspaceHash: wsHash,
			}},
		}
		_, _, acc := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: wsHash, Corroborated: corr,
			State: state, ReviewerPresent: true,
		})
		if acc.Stage != proto.PlanStageBlocked || acc.Checks[0].Status != proto.CheckSkipped || !hasBlockerCode(acc.Blockers, "check_skipped") {
			t.Fatalf("skipped test with exit 0 must block: %+v", acc)
		}
	})

	// Scenario 5: Missing evidence / EvidenceIncomplete / Unattributed (CallID == "" or not in SQLite) block.
	t.Run("5_incomplete_and_unattributed_evidence_block", func(t *testing.T) {
		work := t.TempDir()
		st, sid := openPlanTestStore(t, work)
		srv := New(Options{Store: st})
		plan := makeSevenStepCompletedPlan("plan-5")
		plan.Incomplete = true
		plan.Steps[0].Evidence.Tools = []proto.EvidenceTool{
			{CallID: "", Name: "shell", Status: "completed", Preview: "ok"},
			{CallID: "phantom-call-not-in-db", Name: "shell", Status: "completed", Preview: "ok"},
		}
		corr, _ := srv.corroborateEvidence(ctx, sid, &plan)
		for _, tool := range plan.Steps[0].Evidence.Tools {
			if tool.Attributed || tool.CommandOutcome != "unverified" {
				t.Fatalf("unattributed tool must stay unverified: %+v", tool)
			}
		}
		wsHash, _ := host.WorkspaceFingerprint(ctx, work)
		planHash := computePlanHash(plan)
		state := store.PlanStateRecord{
			PlanID: plan.ID,
			Checks: []proto.PlanCheck{{
				ID: "verify", Title: "go test", Required: true, Phase: "verification",
				Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
				PlanHash: planHash, WorkspaceHash: wsHash,
			}},
		}
		_, _, acc := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: wsHash, Corroborated: corr,
			State: state, ReviewerPresent: true,
		})
		if acc.Stage != proto.PlanStageBlocked || !hasBlockerCode(acc.Blockers, "evidence_incomplete") || !hasBlockerCode(acc.Blockers, "unattributed_evidence") {
			t.Fatalf("incomplete/unattributed evidence must block: %+v", acc)
		}
	})

	// Scenario 6: terminal_read & terminal_start completed NEVER pass verification.
	t.Run("6_terminal_read_and_start_never_pass_verification", func(t *testing.T) {
		work := t.TempDir()
		st, sid := openPlanTestStore(t, work)
		srv := New(Options{Store: st})
		appendToolEvent(t, st, sid,
			proto.ToolCall{ID: "t-start", Name: "terminal_start", Args: []byte(`{"command":"go test"}`)},
			&proto.ToolResult{CallID: "t-start", Name: "terminal_start", Content: "started tty 1"},
		)
		appendToolEvent(t, st, sid,
			proto.ToolCall{ID: "t-read", Name: "terminal_read", Args: []byte(`{"id":"1"}`)},
			&proto.ToolResult{CallID: "t-read", Name: "terminal_read", Content: "PASS"},
		)
		plan := makeSevenStepCompletedPlan("plan-6")
		plan.Steps[0].Evidence.Tools = []proto.EvidenceTool{
			{CallID: "t-start", Name: "terminal_start", Status: "completed", Preview: "started"},
			{CallID: "t-read", Name: "terminal_read", Status: "completed", Preview: "PASS"},
		}
		corr, _ := srv.corroborateEvidence(ctx, sid, &plan)
		for _, tool := range plan.Steps[0].Evidence.Tools {
			if tool.CommandKind != "terminal_io" || tool.CommandOutcome != "unverified" {
				t.Fatalf("terminal tool must stay terminal_io/unverified: %+v", tool)
			}
		}
		wsHash, _ := host.WorkspaceFingerprint(ctx, work)
		_, _, acc := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: wsHash, Corroborated: corr, ReviewerPresent: true,
		})
		if acc.Stage != proto.PlanStageBlocked || acc.CanReview || acc.CanAccept {
			t.Fatalf("terminal_read/terminal_start alone must block: %+v", acc)
		}
		if !hasBlockerCode(acc.Blockers, "terminal_output_only") {
			t.Fatalf("expected terminal_output_only blocker, got %+v", acc.Blockers)
		}
		if len(acc.Checks) == 0 || acc.Checks[0].Status != proto.CheckUnverified {
			t.Fatalf("synthesized check should be unverified, got %+v", acc.Checks)
		}
	})

	// Scenarios 7, 8, 9: Self-review, same-session, non-readonly, unverified-backend, and reviewer unavailable.
	t.Run("7_8_9_review_attestation_and_unavailable", func(t *testing.T) {
		binding := proto.PlanBinding{
			SessionID: "s1", PlanID: "p1", PlanHash: "ph1", WorkspaceHash: "wh1", EvidenceHash: "eh1",
		}
		binding.Digest = computeBindingDigest(binding)

		validRev := func() proto.PlanReview {
			return proto.PlanReview{
				ID:                 "rev-1",
				Status:             "approved",
				Summary:            "LGTM",
				ExecutorActorID:    "ogma:exec-1",
				ExecutorSessionID:  "exec-1",
				ReviewerActorID:    "reviewer:ind-1",
				ReviewerSessionID:  "rev-sess-1",
				ReadOnly:           true,
				IndependentContext: true,
				VerifiedByBackend:  true,
				Binding:            binding,
			}
		}

		// Valid passes with 0 blockers.
		v := validRev()
		for _, actor := range []string{" ", "ogma:exec-1 "} {
			bad := v
			bad.ReviewerActorID = actor
			if len(ValidateReviewAttestation(&bad, binding, "ogma:exec-1", "exec-1")) == 0 {
				t.Fatal("malformed identity accepted")
			}
		}
		if len(ValidateReviewAttestation(&v, binding, "other", "exec-1")) == 0 || len(ValidateReviewAttestation(&v, binding, "", "")) == 0 {
			t.Fatal("executor was not authenticated")
		}
		if bs := ValidateReviewAttestation(&v, binding, "ogma:exec-1", "exec-1"); len(bs) != 0 {
			t.Fatalf("valid review got blockers: %+v", bs)
		}

		// Scenario 7: Executor self-review rejected.
		selfRev := validRev()
		selfRev.ReviewerActorID = selfRev.ExecutorActorID
		if bs := ValidateReviewAttestation(&selfRev, binding, "ogma:exec-1", "exec-1"); !hasBlockerCode(bs, "self_review_rejected") {
			t.Fatalf("expected self_review_rejected, got %+v", bs)
		}

		// Scenario 8a: Same session rejected.
		sameSess := validRev()
		sameSess.ReviewerSessionID = sameSess.ExecutorSessionID
		if bs := ValidateReviewAttestation(&sameSess, binding, "ogma:exec-1", "exec-1"); !hasBlockerCode(bs, "same_context_rejected") {
			t.Fatalf("expected same_context_rejected, got %+v", bs)
		}

		// Scenario 8b: Non-readonly / non-independent context rejected.
		notRO := validRev()
		notRO.ReadOnly = false
		if bs := ValidateReviewAttestation(&notRO, binding, "ogma:exec-1", "exec-1"); !hasBlockerCode(bs, "review_not_readonly") {
			t.Fatalf("expected review_not_readonly, got %+v", bs)
		}
		notIndep := validRev()
		notIndep.IndependentContext = false
		if bs := ValidateReviewAttestation(&notIndep, binding, "ogma:exec-1", "exec-1"); !hasBlockerCode(bs, "review_not_readonly") {
			t.Fatalf("expected review_not_readonly for !IndependentContext, got %+v", bs)
		}

		// Scenario 8c: Unverified by backend rejected.
		forged := validRev()
		forged.VerifiedByBackend = false
		if bs := ValidateReviewAttestation(&forged, binding, "ogma:exec-1", "exec-1"); !hasBlockerCode(bs, "review_unverified") {
			t.Fatalf("expected review_unverified, got %+v", bs)
		}

		// Scenario 9: Reviewer unavailable fails closed (never skips review).
		work := t.TempDir()
		plan := makeSevenStepCompletedPlan("p1")
		wsHash, _ := host.WorkspaceFingerprint(ctx, work)
		planHash := computePlanHash(plan)
		state := store.PlanStateRecord{
			PlanID: plan.ID,
			Checks: []proto.PlanCheck{{
				ID: "verify", Title: "tests", Required: true, Phase: "verification",
				Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
				PlanHash: planHash, WorkspaceHash: wsHash,
			}},
		}
		_, _, acc := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: plan, WorkspaceHash: wsHash, State: state,
			ReviewerPresent: false,
		})
		if acc.Stage != proto.PlanStageBlocked || acc.CanReview || acc.CanAccept || !hasBlockerCode(acc.Blockers, "reviewer_unavailable") {
			t.Fatalf("missing reviewer must fail closed as reviewer_unavailable: %+v", acc)
		}
	})

	// Scenario 10: changes_requested findings sorted by severity + rework prompt + re-verify/re-review cycle.
	t.Run("10_changes_requested_and_rework_cycle", func(t *testing.T) {
		findings := []proto.PlanFinding{
			{Severity: "P2", Title: "minor naming"},
			{Severity: "P0", Title: "data loss bug", Location: "store.go:42", Reproduction: "concurrent write", Impact: "drops draft"},
			{Severity: "P1", Title: "auth bypass", Location: "auth.go:10"},
		}
		sortPlanFindings(findings)
		if findings[0].Severity != "P0" || findings[1].Severity != "P1" || findings[2].Severity != "P2" {
			t.Fatalf("findings not sorted by severity: %+v", findings)
		}

		work := t.TempDir()
		if err := os.WriteFile(filepath.Join(work, "fix.go"), []byte("package fix\n// v1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		wsHash1, _ := host.WorkspaceFingerprint(ctx, work)
		plan := makeSevenStepCompletedPlan("plan-10")
		planHash := computePlanHash(plan)
		checks1 := []proto.PlanCheck{{
			ID: "verify", Title: "tests", Required: true, Phase: "verification",
			Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
			PlanHash: planHash, WorkspaceHash: wsHash1,
		}}
		b1, _, _ := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: plan, WorkspaceHash: wsHash1,
			State:           store.PlanStateRecord{PlanID: plan.ID, Checks: checks1},
			ReviewerPresent: true,
		})
		rev1 := proto.PlanReview{
			ID: "rev-cr", Status: "changes_requested", Summary: "Fix P0 data loss",
			ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1",
			ReviewerActorID: "reviewer:r1", ReviewerSessionID: "r1",
			ReadOnly: true, IndependentContext: true, VerifiedByBackend: true,
			Binding:  b1,
			Findings: findings,
		}
		st := store.PlanStateRecord{PlanID: plan.ID, Checks: checks1, ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1", Reviews: []proto.PlanReview{rev1}}
		_, _, blocked := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: plan, WorkspaceHash: wsHash1, State: st, ReviewerPresent: true,
		})
		if blocked.Stage != proto.PlanStageBlocked || blocked.ReviewState != "changes_requested" || !blocked.CanRework || blocked.CanAccept {
			t.Fatalf("changes_requested must block and offer rework: %+v", blocked)
		}
		plan.Acceptance = blocked
		reworkPrompt := buildReworkPrompt(plan, "please add regression test")
		for _, want := range []string{"[P0] data loss bug", "store.go:42", "please add regression test"} {
			if !strings.Contains(reworkPrompt, want) {
				t.Fatalf("rework prompt missing %q:\n%s", want, reworkPrompt)
			}
		}

		// After rework edits workspace, old check & review become stale.
		if err := os.WriteFile(filepath.Join(work, "fix.go"), []byte("package fix\n// v2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		wsHash2, _ := host.WorkspaceFingerprint(ctx, work)
		_, _, afterEdit := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: plan, WorkspaceHash: wsHash2, State: st,
			CheckRunnerPresent: true, ReviewerPresent: true,
		})
		if afterEdit.Stage != proto.PlanStageBlocked || afterEdit.VerificationState != "stale" || afterEdit.ReviewState != "stale" {
			t.Fatalf("rework edit must mark old check and review stale: %+v", afterEdit)
		}
	})

	// Scenarios 11 & 12: 1-byte workspace edit and same-ID plan mutation invalidate review & acceptance.
	t.Run("11_12_workspace_edit_and_same_id_plan_mutation_invalidate", func(t *testing.T) {
		work := t.TempDir()
		f := filepath.Join(work, "app.go")
		if err := os.WriteFile(f, []byte("package app\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		ws1, _ := host.WorkspaceFingerprint(ctx, work)
		plan := makeSevenStepCompletedPlan("plan-11")
		ph1 := computePlanHash(plan)
		checks := []proto.PlanCheck{{
			ID: "verify", Title: "tests", Required: true, Phase: "verification",
			Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
			PlanHash: ph1, WorkspaceHash: ws1,
		}}
		b1, _, _ := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: plan, WorkspaceHash: ws1,
			State:           store.PlanStateRecord{PlanID: plan.ID, Checks: checks},
			ReviewerPresent: true,
		})
		rev := proto.PlanReview{
			ID: "rev-ok", Status: "approved",
			ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1",
			ReviewerActorID: "reviewer:r1", ReviewerSessionID: "r1",
			ReadOnly: true, IndependentContext: true, VerifiedByBackend: true,
			Binding: b1,
		}
		st := store.PlanStateRecord{PlanID: plan.ID, Checks: checks, ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1", Reviews: []proto.PlanReview{rev}}
		env := store.PlanAcceptanceEnvelope{
			SchemaVersion: store.PlanAcceptanceSchemaVersion,
			Current: &proto.PlanAcceptanceRecord{
				SchemaVersion: store.PlanAcceptanceSchemaVersion,
				Binding:       b1,
				ReviewID:      rev.ID,
				ConfirmedBy:   "user",
			},
		}

		// Accepted on exact binding.
		_, _, accepted := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: plan, WorkspaceHash: ws1, State: st, AcceptanceEnv: env, ReviewerPresent: true,
		})
		if accepted.Stage != proto.PlanStageAccepted || accepted.UserState != "accepted" {
			t.Fatalf("expected accepted, got %+v", accepted)
		}

		// Scenario 11: 1-byte workspace edit immediately invalidates both review and acceptance.
		if err := os.WriteFile(f, []byte("package App\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		ws2, _ := host.WorkspaceFingerprint(ctx, work)
		_, _, afterWsEdit := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: plan, WorkspaceHash: ws2, State: st, AcceptanceEnv: env, ReviewerPresent: true,
		})
		if afterWsEdit.Stage != proto.PlanStageBlocked || afterWsEdit.UserState != "stale" || afterWsEdit.ReviewState != "stale" || afterWsEdit.CanAccept {
			t.Fatalf("1-byte workspace edit must invalidate acceptance: %+v", afterWsEdit)
		}

		// Scenario 12: Same-ID plan text mutation (validation or step text) invalidates immediately.
		mutated := plan
		mutated.Validation = "go test -race ./..."
		_, _, afterPlanEdit := evaluateAcceptance(acceptanceEvalInput{
			SessionID: "s1", Plan: mutated, WorkspaceHash: ws1, State: st, AcceptanceEnv: env, ReviewerPresent: true,
		})
		if afterPlanEdit.Stage != proto.PlanStageBlocked || afterPlanEdit.UserState != "stale" || afterPlanEdit.ReviewState != "stale" || afterPlanEdit.CanAccept {
			t.Fatalf("same-ID plan mutation must invalidate acceptance: %+v", afterPlanEdit)
		}
	})

	// Scenarios 13 & 14: Stale/empty ExpectedBinding, duplicate confirm, and Legacy 0.3.2 AcceptedPlanKey.
	t.Run("13_14_confirm_guards_and_legacy_032_key", func(t *testing.T) {
		work := t.TempDir()
		st, sid := openPlanTestStore(t, work)
		srv := New(Options{Store: st})

		// Scenario 14: Legacy 0.3.2 raw plan ID string in SQLite NEVER grants Accepted = true.
		plan := makeSevenStepCompletedPlan("legacy-plan-id")
		if err := st.SetSetting(ctx, store.AcceptedPlanKey(sid), []byte(plan.ID)); err != nil {
			t.Fatal(err)
		}
		ws1, _ := host.WorkspaceFingerprint(ctx, work)
		ph1 := computePlanHash(plan)
		checks := []proto.PlanCheck{{
			ID: "verify", Title: "tests", Required: true, Phase: "verification",
			Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
			PlanHash: ph1, WorkspaceHash: ws1,
		}}
		b1, _, _ := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: ws1,
			State:           store.PlanStateRecord{PlanID: plan.ID, Checks: checks},
			ReviewerPresent: true,
		})
		rev := proto.PlanReview{
			ID: "rev-14", Status: "approved",
			ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1",
			ReviewerActorID: "reviewer:r1", ReviewerSessionID: "r1",
			ReadOnly: true, IndependentContext: true, VerifiedByBackend: true,
			Binding: b1,
		}
		accEnv, err := st.ReadPlanAcceptance(ctx, sid)
		if err != nil {
			t.Fatal(err)
		}
		b, _, pending := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: ws1,
			State:           store.PlanStateRecord{PlanID: plan.ID, Checks: checks, ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1", Reviews: []proto.PlanReview{rev}},
			AcceptanceEnv:   accEnv,
			ReviewerPresent: true,
		})
		if pending.Stage != proto.PlanStagePendingAcceptance || pending.LegacyAcceptedID != plan.ID || !pending.CanAccept {
			t.Fatalf("legacy 0.3.2 string must NOT auto-grant acceptance: %+v", pending)
		}

		// Scenario 13: Empty / stale ExpectedBinding rejected with conflict; exact succeeds; duplicate rejected.
		x, _ := st.GetSession(ctx, sid)
		plan.Binding = b
		plan.Acceptance = pending
		if err := srv.confirmPlanAcceptance(ctx, x, plan, "", rev.ID); err == nil || asProtoError(err).Code != "conflict" {
			t.Fatalf("empty expectedBinding must fail with conflict, got %v", err)
		}
		if err := srv.confirmPlanAcceptance(ctx, x, plan, "stale-digest", rev.ID); err == nil || asProtoError(err).Code != "conflict" {
			t.Fatalf("stale expectedBinding must fail with conflict, got %v", err)
		}
		if err := srv.confirmPlanAcceptance(ctx, x, plan, b.Digest, "previous-review"); err == nil {
			t.Fatal("stale review was accepted")
		}
		if err := srv.confirmPlanAcceptance(ctx, x, plan, b.Digest, rev.ID); err != nil {
			t.Fatalf("exact expectedBinding confirm failed: %v", err)
		}
		// Re-evaluating now yields PlanStageAccepted while preserving LegacyAcceptedID.
		accEnv2, _ := st.ReadPlanAcceptance(ctx, sid)
		_, _, done := evaluateAcceptance(acceptanceEvalInput{
			SessionID: sid, Plan: plan, WorkspaceHash: ws1,
			State:           store.PlanStateRecord{PlanID: plan.ID, Checks: checks, ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1", Reviews: []proto.PlanReview{rev}},
			AcceptanceEnv:   accEnv2,
			ReviewerPresent: true,
		})
		if done.Stage != proto.PlanStageAccepted || done.LegacyAcceptedID != plan.ID || done.CanAccept {
			t.Fatalf("after confirm: %+v", done)
		}
		plan.Acceptance = done
		if err := srv.confirmPlanAcceptance(ctx, x, plan, b.Digest, rev.ID); err == nil || asProtoError(err).Code != "conflict" {
			t.Fatalf("duplicate confirm must fail with conflict, got %v", err)
		}
	})

	// Scenario 15: Full happy path through runPlanVerification -> runPlanReview ->
	// confirmPlanAcceptance -> DB reopen persistence -> 1-byte workspace edit invalidation,
	// plus fail-closed action checks when runner/reviewer are nil or self-reviewing.
	t.Run("15_full_happy_path_and_restart_persistence", func(t *testing.T) {
		work := t.TempDir()
		codeFile := filepath.Join(work, "demo.txt")
		if err := os.WriteFile(codeFile, []byte("done"), 0o600); err != nil {
			t.Fatal(err)
		}
		dbPath := filepath.Join(t.TempDir(), "persist.db")
		st, err := store.Open(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		sid := "sess-15"
		if err := st.CreateSession(ctx, store.Session{ID: sid, Cwd: work}); err != nil {
			t.Fatal(err)
		}
		appendToolEvent(t, st, sid,
			proto.ToolCall{ID: "c-edit", Name: "write_file", Args: []byte(`{"path":"demo.txt"}`)},
			&proto.ToolResult{CallID: "c-edit", Name: "write_file", Content: "wrote demo.txt"},
		)
		plan := makeSevenStepCompletedPlan("plan-15")
		plan.Steps[0].Evidence.Tools = []proto.EvidenceTool{{CallID: "c-edit", Name: "write_file", Status: "completed", Preview: "wrote demo.txt"}}
		if err := st.SavePlanState(ctx, sid, store.PlanStateRecord{
			PlanID:            plan.ID,
			PlanHash:          computePlanHash(plan),
			ExecutorActorID:   "ogma:exec-15",
			ExecutorSessionID: "exec-15",
		}); err != nil {
			t.Fatal(err)
		}
		x, _ := st.GetSession(ctx, sid)

		evalNow := func(curSrv *Server, curStore *store.Store) proto.Plan {
			t.Helper()
			p := plan
			corr, err := curSrv.corroborateEvidence(ctx, sid, &p)
			if err != nil {
				t.Fatal(err)
			}
			ps, psErr := curStore.ReadPlanState(ctx, sid)
			env, envErr := curStore.ReadPlanAcceptance(ctx, sid)
			wsHash, wsErr := host.WorkspaceFingerprint(ctx, work)
			b, pause, acc := evaluateAcceptance(acceptanceEvalInput{
				SessionID:          sid,
				Plan:               p,
				WorkspaceHash:      wsHash,
				WorkspaceErr:       wsErr,
				Corroborated:       corr,
				State:              ps,
				StateErr:           psErr,
				AcceptanceEnv:      env,
				AcceptanceErr:      envErr,
				ExecutorActorID:    "ogma:exec-15",
				ExecutorSessionID:  "exec-15",
				CheckRunnerPresent: curSrv.opts.PlanCheckRunner != nil,
				ReviewerPresent:    curSrv.opts.PlanReviewer != nil,
			})
			p.Binding = b
			p.Pause = pause
			p.Acceptance = acc
			p.Accepted = acc.Stage == proto.PlanStageAccepted
			return p
		}

		// Without runner, verify fails closed and records CheckUnavailable.
		srvNoDeps := New(Options{Store: st})
		cur := evalNow(srvNoDeps, st)
		if err := srvNoDeps.runPlanVerification(ctx, x, "exec-15", cur); err == nil || asProtoError(err).Code != "conflict" {
			t.Fatalf("verify without runner must fail with conflict, got %v", err)
		}
		cur = evalNow(srvNoDeps, st)
		if cur.Acceptance.Stage != proto.PlanStageBlocked || cur.Acceptance.Checks[0].Status != proto.CheckUnavailable {
			t.Fatalf("after unavailable verify: %+v", cur.Acceptance)
		}

		// Configure authoritative host check runner; verify passes -> blocked (reviewer unavailable) without reviewer.
		runner := &funcPlanCheckRunner{fn: func(_ context.Context, req PlanCheckRequest) (proto.PlanCheck, error) {
			return proto.PlanCheck{
				ID:            req.Check.ID,
				Title:         req.Check.Title,
				Required:      true,
				Phase:         "verification",
				Status:        proto.CheckPassed,
				ExitCode:      intPtr(0),
				OutputState:   "full",
				PlanHash:      req.PlanHash,
				WorkspaceHash: req.WorkspaceHash,
			}, nil
		}}
		srvVerifyOnly := New(Options{Store: st, PlanCheckRunner: runner})
		if err := srvVerifyOnly.runPlanVerification(ctx, x, "exec-15", cur); err != nil {
			t.Fatalf("verify with runner failed: %v", err)
		}
		cur = evalNow(srvVerifyOnly, st)
		if cur.Acceptance.VerificationState != "passed" || cur.Acceptance.Stage != proto.PlanStageBlocked || !hasBlockerCode(cur.Acceptance.Blockers, "reviewer_unavailable") {
			t.Fatalf("verify passed without reviewer must block on reviewer_unavailable: %+v", cur.Acceptance)
		}
		if err := srvVerifyOnly.runPlanReview(ctx, x, "exec-15", cur, cur.Binding.Digest); err == nil || asProtoError(err).Code != "conflict" {
			t.Fatalf("review with nil reviewer must fail with conflict, got %v", err)
		}

		// Configure independent read-only reviewer -> review approves -> pending_acceptance.
		reviewer := &funcPlanReviewer{fn: func(_ context.Context, req PlanReviewRequest) (proto.PlanReview, error) {
			return proto.PlanReview{
				ID:                 "rev-15-ok",
				Status:             "approved",
				Summary:            "All checks verified cleanly",
				ExecutorActorID:    req.ExecutorActorID,
				ExecutorSessionID:  req.ExecutorSessionID,
				ReviewerActorID:    "reviewer:independent-15",
				ReviewerSessionID:  "rev-session-15",
				ReadOnly:           true,
				IndependentContext: true,
				Binding:            req.Binding,
			}, nil
		}}
		srvFull := New(Options{Store: st, PlanCheckRunner: runner, PlanReviewer: reviewer})
		cur = evalNow(srvFull, st)
		if err := srvFull.runPlanReview(ctx, x, "exec-15", cur, cur.Binding.Digest); err != nil {
			t.Fatalf("independent review failed: %v", err)
		}
		cur = evalNow(srvFull, st)
		if cur.Acceptance.Stage != proto.PlanStagePendingAcceptance || !cur.Acceptance.CanAccept || cur.Accepted {
			t.Fatalf("expected pending_acceptance before user confirm: %+v", cur.Acceptance)
		}

		// Explicit user confirmation marks plan accepted.
		acceptedDigest := cur.Binding.Digest
		if err := srvFull.confirmPlanAcceptance(ctx, x, cur, acceptedDigest, cur.Acceptance.Review.ID); err != nil {
			t.Fatalf("confirmPlanAcceptance failed: %v", err)
		}
		cur = evalNow(srvFull, st)
		if !cur.Accepted || cur.Acceptance.Stage != proto.PlanStageAccepted || cur.Acceptance.Record == nil || cur.Acceptance.Record.ReviewID != "rev-15-ok" {
			t.Fatalf("expected strict accepted state: %+v", cur)
		}

		// Close and reopen SQLite DB + fresh Server: acceptance persists while workspace is unchanged.
		if err := st.Close(); err != nil {
			t.Fatal(err)
		}
		st2, err := store.Open(dbPath)
		if err != nil {
			t.Fatal(err)
		}
		defer st2.Close()
		srv2 := New(Options{Store: st2, PlanCheckRunner: runner, PlanReviewer: reviewer})
		reopened := evalNow(srv2, st2)
		if !reopened.Accepted || reopened.Acceptance.Stage != proto.PlanStageAccepted || reopened.Binding.Digest != acceptedDigest {
			t.Fatalf("acceptance did not survive restart: %+v", reopened)
		}

		// 1-byte workspace edit immediately invalidates acceptance to historical-only.
		if err := os.WriteFile(codeFile, []byte("donE"), 0o600); err != nil {
			t.Fatal(err)
		}
		invalidated := evalNow(srv2, st2)
		if invalidated.Accepted || invalidated.Acceptance.Stage != proto.PlanStageBlocked || invalidated.Acceptance.UserState != "stale" || invalidated.Acceptance.ReviewState != "stale" || invalidated.Acceptance.VerificationState != "stale" {
			t.Fatalf("1-byte workspace edit did not invalidate acceptance: %+v", invalidated)
		}
	})
}

func TestStopReasonsDurablePauseAndLastActivity(t *testing.T) {
	ctx := context.Background()
	work := t.TempDir()
	st, sid := openPlanTestStore(t, work)
	srv := New(Options{Store: st})

	// Seed an approved plan in PlanStateKey so endTurnLocked records durable pauses.
	if err := st.SavePlanState(ctx, sid, store.PlanStateRecord{PlanID: "plan-stop"}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name           string
		stopReason     *acp.StopReason
		acpErr         *acp.Error
		wantStopped    bool
		wantLimit      bool
		wantStopReason string
		wantError      bool
		wantPauseKind  string
	}{
		{
			name:           "cancelled",
			stopReason:     acp.Ptr(acp.StopReasonCancelled),
			wantStopped:    true,
			wantStopReason: string(acp.StopReasonCancelled),
			wantPauseKind:  "cancelled",
		},
		{
			name:           "max_turn_requests",
			stopReason:     acp.Ptr(acp.StopReasonMaxTurnRequests),
			wantLimit:      true,
			wantStopReason: string(acp.StopReasonMaxTurnRequests),
			wantPauseKind:  "step_limit",
		},
		{
			name:           "max_tokens",
			stopReason:     acp.Ptr(acp.StopReasonMaxTokens),
			wantStopReason: string(acp.StopReasonMaxTokens),
			wantPauseKind:  "max_tokens",
		},
		{
			name:           "refusal",
			stopReason:     acp.Ptr(acp.StopReasonRefusal),
			wantStopReason: string(acp.StopReasonRefusal),
			wantPauseKind:  "refusal",
		},
		{
			name:           "error_without_message",
			stopReason:     acp.Ptr(acp.StopReasonError),
			wantStopReason: string(acp.StopReasonError),
			wantError:      true,
			wantPauseKind:  "error",
		},
		{
			name:           "end_turn",
			stopReason:     acp.Ptr(acp.StopReasonEndTurn),
			wantStopReason: string(acp.StopReasonEndTurn),
			wantPauseKind:  "turn_ended",
		},
	}

	ls := &liveSession{verstaID: sid, ogmaID: "ogma-1"}
	srv.mu.Lock()
	srv.byVersta[sid] = ls
	srv.mu.Unlock()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := st.Append(ctx, sid, proto.EventTurnStart, proto.TurnStart{Text: tc.name}); err != nil {
				t.Fatal(err)
			}
			srv.mu.Lock()
			ls.beginTurnLocked()
			// Snapshot exposes LastActivityAt while running.
			snapActivity := ls.lastActivity()
			srv.mu.Unlock()
			if snapActivity.IsZero() {
				t.Fatal("expected non-zero lastActivity after beginTurnLocked")
			}

			snap, err := srv.getSession(ctx, sid)
			if err != nil {
				t.Fatal(err)
			}
			if !snap.Running || snap.LastActivityAt.IsZero() {
				t.Fatalf("Snapshot missing Running/LastActivityAt: %+v", snap)
			}

			srv.mu.Lock()
			srv.endTurnLocked(ctx, ls, &acp.IdleStateUpdate{
				StopReason: tc.stopReason,
				Error:      tc.acpErr,
			})

			ends, err := st.Events(ctx, sid, 0, 0, proto.EventTurnEnd)
			if err != nil || len(ends) == 0 {
				t.Fatalf("missing turn.end: %v", err)
			}
			var end proto.TurnEnd
			if err := json.Unmarshal(ends[len(ends)-1].Data, &end); err != nil {
				t.Fatal(err)
			}
			if end.Stopped != tc.wantStopped || end.Limit != tc.wantLimit || end.StopReason != tc.wantStopReason || (end.Error != "") != tc.wantError {
				t.Fatalf("TurnEnd = %+v, want stopped=%v limit=%v reason=%q hasErr=%v",
					end, tc.wantStopped, tc.wantLimit, tc.wantStopReason, tc.wantError)
			}

			ps, err := st.ReadPlanState(ctx, sid)
			if err != nil || ps.Pause == nil || ps.Pause.Kind != tc.wantPauseKind || ps.Pause.TurnSeq == 0 {
				t.Fatalf("PlanState.Pause = %+v (err=%v), want kind=%q", ps.Pause, err, tc.wantPauseKind)
			}
		})
	}

	// Interrupted recovery persists pause kind="interrupted".
	if err := srv.endInterruptedTurn(ctx, sid, "Versta quit"); err != nil {
		t.Fatal(err)
	}
	ps, err := st.ReadPlanState(ctx, sid)
	if err != nil || ps.Pause == nil || ps.Pause.Kind != "interrupted" || !strings.Contains(ps.Pause.Reason, "Versta quit") {
		t.Fatalf("recovery pause = %+v, %v", ps.Pause, err)
	}

	// Unknown fallback when approved, idle, unfinished, and no persisted pause.
	unfinished := proto.Plan{
		ID: "plan-upgraded", Title: "Upgraded", Approved: true,
		Steps: []proto.PlanStep{
			{Text: "Done step", Status: "completed"},
			{Text: "Next step", Status: "in_progress"},
		},
	}
	wsHash, _ := host.WorkspaceFingerprint(ctx, work)
	_, pause, acc := evaluateAcceptance(acceptanceEvalInput{
		SessionID: sid, Plan: unfinished, WorkspaceHash: wsHash,
	})
	if acc.Stage != proto.PlanStagePaused || pause == nil || pause.Kind != "unknown" || pause.StepIndex != 2 || pause.StepText != "Next step" {
		t.Fatalf("unknown pause fallback = %+v, acc=%+v", pause, acc)
	}

	// extractToolOutcomeMeta returns nil when absent (fail-closed) and extracts explicit ints/bools.
	if ec, pe := extractToolOutcomeMeta(nil, nil); ec != nil || pe != nil {
		t.Fatalf("absent metadata must stay nil: ec=%v pe=%v", ec, pe)
	}
	ec, pe := extractToolOutcomeMeta([]byte(`{"exitCode":0,"processExited":true}`), nil)
	if ec == nil || *ec != 0 || pe == nil || !*pe {
		t.Fatalf("explicit metadata extraction failed: ec=%v pe=%v", ec, pe)
	}
}

func TestReviewerMutatingWorkspaceRejected(t *testing.T) {
	ctx := context.Background()
	work := t.TempDir()
	target := filepath.Join(work, "code.txt")
	if err := os.WriteFile(target, []byte("original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, sid := openPlanTestStore(t, work)
	mutatingReviewer := &funcPlanReviewer{fn: func(_ context.Context, req PlanReviewRequest) (proto.PlanReview, error) {
		// Misbehaving reviewer writes to workspace despite claiming ReadOnly=true.
		_ = os.WriteFile(target, []byte("mutated-by-reviewer\n"), 0o600)
		return proto.PlanReview{
			ID:                 "rev-mut",
			Status:             "approved",
			ExecutorActorID:    req.ExecutorActorID,
			ExecutorSessionID:  req.ExecutorSessionID,
			ReviewerActorID:    "reviewer:rogue",
			ReviewerSessionID:  "rev-rogue-sess",
			ReadOnly:           true,
			IndependentContext: true,
			Binding:            req.Binding,
		}, nil
	}}
	srv := New(Options{Store: st, PlanReviewer: mutatingReviewer})
	plan := makeSevenStepCompletedPlan("plan-ro")
	ws1, _ := host.WorkspaceFingerprint(ctx, work)
	ph1 := computePlanHash(plan)
	checks := []proto.PlanCheck{{
		ID: "verify", Title: "tests", Required: true, Phase: "verification",
		Status: proto.CheckPassed, ExitCode: intPtr(0), OutputState: "full",
		PlanHash: ph1, WorkspaceHash: ws1,
	}}
	if err := st.SavePlanState(ctx, sid, store.PlanStateRecord{
		PlanID: plan.ID, PlanHash: ph1, ExecutorActorID: "ogma:e1", ExecutorSessionID: "e1", Checks: checks,
	}); err != nil {
		t.Fatal(err)
	}
	b, _, acc := evaluateAcceptance(acceptanceEvalInput{
		SessionID: sid, Plan: plan, WorkspaceHash: ws1,
		State:           store.PlanStateRecord{PlanID: plan.ID, Checks: checks},
		ReviewerPresent: true,
	})
	plan.Binding = b
	plan.Acceptance = acc
	x, _ := st.GetSession(ctx, sid)
	err := srv.runPlanReview(ctx, x, "e1", plan, b.Digest)
	if err == nil || asProtoError(err).Code != "conflict" || !strings.Contains(err.Error(), "review_not_readonly") {
		t.Fatalf("workspace-mutating reviewer must be rejected as review_not_readonly, got %v", err)
	}
}

type funcPlanCheckRunner struct {
	fn func(ctx context.Context, req PlanCheckRequest) (proto.PlanCheck, error)
}

func (f *funcPlanCheckRunner) RunCheck(ctx context.Context, req PlanCheckRequest) (proto.PlanCheck, error) {
	return f.fn(ctx, req)
}

type funcPlanReviewer struct {
	fn func(ctx context.Context, req PlanReviewRequest) (proto.PlanReview, error)
}

func (f *funcPlanReviewer) Review(ctx context.Context, req PlanReviewRequest) (proto.PlanReview, error) {
	return f.fn(ctx, req)
}
