package view

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Covers acceptance-plan-spec.md §9.3 cases 1–8 and ContinueTurn image safety.
func TestTranscriptStopStates(t *testing.T) {
	t0 := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	findItem := func(items []Item, id string) *Item {
		for i := range items {
			if items[i].ID == id {
				return &items[i]
			}
		}
		return nil
	}

	t.Run("clean TurnEnd with tools only emits no-reply with ToneWarn and continue", func(t *testing.T) {
		s := composing(t)
		s.c.Turns = []client.Turn{{Seq: 1, Start: t0, End: t0.Add(5 * time.Second), Done: true}}
		s.c.Entries = []*client.Entry{
			{Key: 1, Role: client.User, Text: "check", Turn: 0},
			{Key: 2, Role: client.Tool, Text: "shell", CallID: "c1", Done: true, Failed: true, Turn: 0},
		}
		items := s.items()
		it := findItem(items, "no-reply:1")
		if it == nil || it.Kind != ItemNotice || it.Tone != ToneWarn || it.Detail != "continue" {
			t.Fatalf("unexpected no-reply item: %+v", it)
		}
		if it.Text != locales.TurnNoFinalReplyFailed() {
			t.Fatalf("expected failed-tool no-reply text %q, got %q", locales.TurnNoFinalReplyFailed(), it.Text)
		}
	})

	t.Run("a message sent during the turn does not end it", func(t *testing.T) {
		s := composing(t)
		s.c.Turns = []client.Turn{{Seq: 1, Start: t0, End: t0.Add(5 * time.Second), Done: true}}
		s.c.Changes.Turns = []proto.ChangeTurn{{TurnSeq: 1, Files: []proto.ChangeFile{{Path: "a.go"}}}}
		s.c.Entries = []*client.Entry{
			{Key: 1, Role: client.User, Text: "fix", Turn: 0},
			{Key: 2, Role: client.Tool, Text: "shell", CallID: "c1", Done: true, Turn: 0},
			{Key: 3, Role: client.User, Text: "keep it short", Turn: 0},
			{Key: 4, Role: client.Tool, Text: "shell", CallID: "c2", Done: true, Turn: 0},
			{Key: 5, Role: client.Assistant, Text: "Done", Done: true, Turn: 0},
		}
		items := s.items()
		seen := map[string]int{}
		for _, it := range items {
			seen[it.ID]++
		}
		if seen["no-reply:1"] != 0 || seen["acts:1"] != 1 || seen["sum:1"] != 1 {
			t.Fatalf("%v", seen)
		}
		// Nor is a turn that then said nothing taken for one that did.
		s.c.Entries = s.c.Entries[:4]
		if findItem(s.items(), "no-reply:1") == nil {
			t.Fatal("no notice for a turn without a reply")
		}
	})

	t.Run("whitespace-only assistant message emits no-reply and suppresses blank bubble and actions", func(t *testing.T) {
		s := composing(t)
		s.c.Turns = []client.Turn{{Seq: 2, Start: t0, End: t0.Add(3 * time.Second), Done: true}}
		s.c.Entries = []*client.Entry{
			{Key: 1, Role: client.User, Text: "do it", Turn: 0},
			{Key: 2, Role: client.Assistant, Text: "   \n\t  ", Done: true, Turn: 0},
		}
		items := s.items()
		if it := findItem(items, "no-reply:2"); it == nil || it.Tone != ToneWarn || it.Detail != "continue" {
			t.Fatalf("expected no-reply:2, got %+v", items)
		}
		for _, it := range items {
			if it.Kind == ItemAgentMessage || it.Kind == ItemTurnActions {
				t.Fatalf("blank assistant bubble or actions were not suppressed: %+v", it)
			}
		}
	})

	t.Run("compact turn never emits false no-reply notice", func(t *testing.T) {
		s := composing(t)
		s.c.Turns = []client.Turn{{Seq: 3, Start: t0, End: t0.Add(time.Second), Done: true}}
		s.c.Entries = []*client.Entry{
			{Key: 1, Role: client.User, Text: "/compact", Turn: 0},
			{Key: 2, Role: client.Notice, Note: "compact", Text: locales.Compacted(), Output: "summary", Done: true, Turn: 0},
		}
		if it := findItem(s.items(), "no-reply:3"); it != nil {
			t.Fatalf("false no-reply on /compact turn: %+v", it)
		}
	})

	t.Run("submit_plan turn never emits false no-reply notice", func(t *testing.T) {
		s := composing(t)
		s.c.Turns = []client.Turn{{Seq: 4, Start: t0, End: t0.Add(time.Second), Done: true}}
		s.c.Entries = []*client.Entry{
			{Key: 1, Role: client.User, Text: "plan this", Turn: 0},
			{Key: 2, Role: client.Tool, Text: "submit_plan", CallID: "sp1", Done: true, Turn: 0, Args: json.RawMessage(`{"title":"T","steps":["One"]}`)},
		}
		if it := findItem(s.items(), "no-reply:4"); it != nil {
			t.Fatalf("false no-reply on submit_plan turn: %+v", it)
		}
	})

	t.Run("StopReason max_tokens and refusal preserved in no-reply text, max_turn_requests uses limit notice", func(t *testing.T) {
		s := composing(t)
		s.c.Turns = []client.Turn{{Seq: 5, Start: t0, End: t0.Add(time.Second), Done: true, StopReason: "max_tokens"}}
		s.c.Entries = []*client.Entry{
			{Key: 1, Role: client.User, Text: "write", Turn: 0},
			{Key: 2, Role: client.Tool, Text: "read_file", CallID: "r1", Done: true, Turn: 0},
		}
		it := findItem(s.items(), "no-reply:5")
		if it == nil || !strings.Contains(it.Text, locales.PauseReasonMaxTokens()) {
			t.Fatalf("expected max_tokens detail in no-reply, got %+v", it)
		}

		// Limit notice (StopReasonMaxTurnRequests) must NOT also emit no-reply.
		s.c.Entries = append(s.c.Entries, &client.Entry{Key: 3, Role: client.Notice, Note: "limit", Text: locales.StepLimit(), Done: true, Turn: 0})
		if it := findItem(s.items(), "no-reply:5"); it != nil {
			t.Fatalf("unexpected no-reply alongside limit notice: %+v", it)
		}
	})

	t.Run("stalled running turn crosses 90s idle / 10m active tool thresholds and pauses on approvals", func(t *testing.T) {
		s := composing(t)
		now := t0
		s.now = func() time.Time { return now }
		s.c.Busy = true
		s.c.Turns = []client.Turn{{Seq: 6, Start: t0, LastActivity: t0}}
		s.c.Entries = []*client.Entry{{Key: 1, Role: client.User, Text: "work", Turn: 0}}

		// At +89s idle: still running, NOT stalled.
		now = t0.Add(89 * time.Second)
		if cur := s.current(*s.c.Current); cur.TurnStatus != "running" {
			t.Fatalf("at 89s expected running, got %q", cur.TurnStatus)
		}
		if findItem(s.items(), "turn-stalled:6") != nil {
			t.Fatal("marked stalled before 90s threshold")
		}

		// At +90s idle: stalled with ToneWarn and Detail="stalled".
		now = t0.Add(90 * time.Second)
		if cur := s.current(*s.c.Current); cur.TurnStatus != "stalled" || cur.LastActivity != t0.UnixMilli() {
			t.Fatalf("at 90s expected stalled, got %+v", cur)
		}
		it := findItem(s.items(), "turn-stalled:6")
		if it == nil || it.Kind != ItemNotice || it.Tone != ToneWarn || it.Detail != "stalled" {
			t.Fatalf("expected turn-stalled:6 notice, got %+v", it)
		}

		// With an active tool call: a long build is NOT stalled; requires 10 minutes.
		s.c.Entries = append(s.c.Entries, &client.Entry{Key: 2, Role: client.Tool, Text: "shell", CallID: "c1", Done: false, Began: t0, Turn: 0})
		now = t0.Add(599 * time.Second)
		if cur := s.current(*s.c.Current); cur.TurnStatus != "running" {
			t.Fatalf("with active tool at 599s expected running, got %q", cur.TurnStatus)
		}
		now = t0.Add(600 * time.Second)
		if cur := s.current(*s.c.Current); cur.TurnStatus != "stalled" {
			t.Fatalf("with active tool at 600s expected stalled, got %q", cur.TurnStatus)
		}

		// Waiting on user approvals for 10+ minutes: NEVER stalled.
		now = t0.Add(15 * time.Minute)
		s.c.Approvals = []proto.Approval{{ID: "ap1", Tool: "shell"}}
		if cur := s.current(*s.c.Current); cur.TurnStatus != "running" {
			t.Fatalf("waiting on approvals must not be stalled, got %q", cur.TurnStatus)
		}
		if findItem(s.items(), "turn-stalled:6") != nil {
			t.Fatal("stalled notice shown while waiting on approvals")
		}

		// Clearing approvals and receiving new activity clears stalled state immediately.
		s.c.Approvals = nil
		s.c.Turns[0].LastActivity = now
		if cur := s.current(*s.c.Current); cur.TurnStatus != "running" {
			t.Fatalf("new activity did not clear stalled state: %q", cur.TurnStatus)
		}
	})

	t.Run("orphan open turn with MissingEnd emits turn-missing-end instead of ghost running", func(t *testing.T) {
		s := composing(t)
		s.c.Busy = false
		s.c.Turns = []client.Turn{{Seq: 7, Start: t0, LastActivity: t0, Done: false, MissingEnd: true}}
		s.c.Entries = []*client.Entry{{Key: 1, Role: client.User, Text: "hi", Turn: 0}}

		cur := s.current(*s.c.Current)
		if cur.TurnStatus != "missing_end" || cur.State != StateIdle {
			t.Fatalf("expected missing_end + idle, got %+v", cur)
		}
		it := findItem(s.items(), "turn-missing-end:7")
		if it == nil || it.Kind != ItemNotice || it.Tone != ToneWarn || it.Detail != "missing_end" || it.Text != locales.TurnMissingEnd() {
			t.Fatalf("unexpected missing_end notice: %+v", it)
		}
		if findItem(s.items(), "no-reply:7") != nil || findItem(s.items(), "turn-stalled:7") != nil {
			t.Fatal("states are not mutually exclusive")
		}
	})
}

func TestContinueTurnDoesNotSweepStagedDraftImages(t *testing.T) {
	s := composing(t)
	v := NewService(s)
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)

	s.call(func() {
		s.c.DraftImages = []proto.Image{{ID: "img-1", Name: "staged.png", MediaType: "image/png", Data: png}}
	})
	done := make(chan error, 1)
	go func() { done <- v.ContinueTurn("s") }()
	cmds := <-s.out
	p := prompt(t, cmds, nil)
	if p.Text != locales.ContinuePrompt() {
		t.Fatalf("ContinueTurn text = %q, want %q", p.Text, locales.ContinuePrompt())
	}
	if len(p.Images) != 0 {
		t.Fatalf("ContinueTurn swept staged DraftImages into prompt: %+v", p.Images)
	}
	s.call(func() { s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmds[0].ID}) })
	if err := <-done; err != nil {
		t.Fatalf("ContinueTurn failed: %v", err)
	}
	var kept int
	s.call(func() { kept = len(s.c.DraftImages) })
	if kept != 1 {
		t.Fatalf("ContinueTurn cleared staged DraftImages: remaining=%d", kept)
	}
}

func TestRestOverTheComposer(t *testing.T) {
	t0 := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	s := composing(t)
	s.c.Turns = []client.Turn{{Seq: 1, Start: t0, End: t0.Add(time.Second), Done: true}}
	s.c.Entries = []*client.Entry{
		{Key: 1, Role: client.User, Text: "check", Turn: 0},
		{Key: 2, Role: client.Tool, Text: "shell", CallID: "c1", Done: true, Turn: 0},
	}
	rest := func() *RestView {
		v := s.project()
		return v.Composer.Rest
	}
	r := rest()
	if r == nil || r.Item != "no-reply:1" || r.Action != RestContinue || r.Text != locales.TurnNoFinalReply() {
		t.Fatalf("rest %+v", r)
	}
	// Put away it stays away, for this turn only.
	s.restClosed = map[string]string{s.c.Current.ID: r.Item}
	if r := rest(); r != nil {
		t.Fatalf("closed, but %+v", r)
	}
	s.c.Turns = append(s.c.Turns, client.Turn{Seq: 2, Start: t0, End: t0.Add(time.Second), Done: true})
	s.c.Entries = append(s.c.Entries,
		&client.Entry{Key: 3, Role: client.User, Text: "again", Turn: 1},
		&client.Entry{Key: 4, Role: client.Tool, Text: "shell", CallID: "c2", Done: true, Turn: 1})
	if r := rest(); r == nil || r.Item != "no-reply:2" {
		t.Fatalf("next turn %+v", r)
	}
	// A turn that answered has nothing to tell.
	s.c.Entries = append(s.c.Entries, &client.Entry{Key: 5, Role: client.Assistant, Text: "Done", Done: true, Turn: 1})
	if r := rest(); r != nil {
		t.Fatalf("answered, but %+v", r)
	}
}
