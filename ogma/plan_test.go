package ogma

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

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

	if n, text := inferPauseStep([]proto.PlanStep{{Text: "Done step", Status: "completed"}, {Text: "Next step", Status: "in_progress"}}); n != 2 || text != "Next step" {
		t.Fatalf("paused at %d %q", n, text)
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

func TestPlanEvidenceSummaryAndLegacyDetails(t *testing.T) {
	for _, tc := range []struct{ name, tools string }{
		{"summary", `[{"status":"completed"},{"status":"failed"},{"status":"cancelled"},{"status":"unknown"}]`},
		{"legacy", `[{"name":"submit_plan","status":"completed"},{"name":"update_plan","status":"completed"},{"name":"update_plan_step","status":"completed"},{"name":"read_file","status":"completed","preview":"private contents"},{"name":"shell","status":"failed","callId":"private id"},{"name":"edit","status":"cancelled"},{"name":"shell","status":"future"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reply planReply
			if err := json.Unmarshal([]byte(`{
				"plan":{"id":"p","title":"Fix","steps":["Read"]},
				"progress":{"planId":"p","steps":[{"text":"Read","status":"completed","evidence":{"reliable":2,"observed":1,"tools":`+tc.tools+`}}],
				"unassigned":{"tools":[{"status":"failed"}]},"evidenceIncomplete":true}}`), &reply); err != nil {
				t.Fatal(err)
			}
			got := reply.plan()
			want := proto.PlanEvidence{Recorded: 2, Observed: 1, Completed: 1, Failed: 1, Cancelled: 1, Unknown: 1}
			if !got.EvidenceIncomplete || got.Unassigned.Failed != 1 || len(got.Steps) != 1 || got.Steps[0].Evidence != want {
				t.Fatalf("lost or misattributed evidence: %+v", got)
			}
			if b, err := json.Marshal(got); err != nil || strings.Contains(string(b), "private") {
				t.Fatalf("unexpected plan contents: %s %v", b, err)
			}
			reply.Progress.PlanID = "earlier"
			if old := reply.plan(); old.Approved || old.EvidenceIncomplete || old.Steps[0].Evidence != (proto.PlanEvidence{}) {
				t.Fatalf("inherited another plan's evidence: %+v", old)
			}
		})
	}
}

func TestPauseSkipsClosedSteps(t *testing.T) {
	steps := []proto.PlanStep{{Status: "blocked"}, {Status: "skipped"}, {Status: "pending", Text: "Verify"}}
	if n, text := inferPauseStep(steps); n != 3 || text != "Verify" {
		t.Fatalf("paused at %d %q", n, text)
	}
}
