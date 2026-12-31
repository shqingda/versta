package ogma

import (
	"slices"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestExternalPlanOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		reports []string
		end     proto.TurnEnd
		want    []string
		pause   string
	}{
		{"no progress", nil, proto.TurnEnd{}, []string{"unreported", "unreported"}, ""},
		{"completed", []string{"completed", "completed"}, proto.TurnEnd{}, []string{"completed", "completed"}, ""},
		{"exceptions", []string{"failed", "blocked", "skipped", "canceled"}, proto.TurnEnd{}, []string{"failed", "blocked", "skipped", "cancelled"}, ""},
		{"partial", []string{"completed", "pending"}, proto.TurnEnd{}, []string{"completed", "pending"}, "turn_ended"},
		{"interrupted", nil, proto.TurnEnd{Stopped: true}, []string{"pending", "pending"}, "cancelled"},
		{"context limit", nil, proto.TurnEnd{StopReason: "max_tokens"}, []string{"pending", "pending"}, "max_tokens"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			st, id := openPlanTestStore(t, t.TempDir())
			srv := New(Options{Store: st})
			turn := &externalTurn{s: srv, x: store.Session{ID: id}}
			srv.saveExternalPlan(ctx, id, &proto.Plan{ID: "p", Approved: true, Steps: []proto.PlanStep{
				{Text: "Edit", Status: "pending"}, {Text: "Check", Status: "pending"},
			}})
			var todos []agentTodo
			for _, status := range tc.reports {
				todos = append(todos, agentTodo{Content: status, Status: status})
			}
			turn.progress(todos)
			srv.endExternalPlan(ctx, turn, tc.end)
			p, err := srv.externalPlan(ctx, turn.x)
			if err != nil || len(p.Steps) != len(tc.want) || p.Complete() != (tc.pause == "") {
				t.Fatalf("plan %+v, err %v", p, err)
			}
			if tc.pause != "" && (p.Pause == nil || p.Pause.Kind != tc.pause) || tc.pause == "" && p.Pause != nil {
				t.Fatalf("pause %+v, want %q", p.Pause, tc.pause)
			}
			for i, want := range tc.want {
				if got := p.Steps[i].Status; got != want {
					t.Errorf("step %d: got %q, want %q", i, got, want)
				}
			}
		})
	}
}

func TestParsePlan(t *testing.T) {
	for name, tc := range map[string]struct {
		text  string
		sure  bool
		title string
		steps []string
	}{
		"numbered": {"# Fix **it**\n\nWhy.\n\n1. Read `a.go`\n   - detail\n2. Edit it\n\n## Check\n1. Test\n", false, "Fix it", []string{"Read a.go", "Edit it"}},
		"prose":    {"The code is fine.\n\n- one\n- two\n", false, "", nil},
		"question": {"1. Which file?\n2. 改哪个？\n", false, "", nil},
		"bullets":  {"# P\n- [ ] one\n- two\n", true, "P", []string{"one", "two"}},
		"code":     {"```\n1. no\n```\n1. yes\n", false, "", []string{"yes"}},
		"whole":    {"Just rename it.", true, "", []string{"Just rename it."}},
	} {
		title, steps := parsePlan(tc.text, tc.sure)
		if title != tc.title || !slices.Equal(steps, tc.steps) {
			t.Errorf("%s: %q %q", name, title, steps)
		}
	}
}
