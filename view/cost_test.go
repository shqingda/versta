package view

import (
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestTokens(t *testing.T) {
	for n, want := range map[int]string{0: "0", 820: "820", 1000: "1K", 18_234: "18.2K", 200_000: "200K", 999_700: "1M", 1_050_000: "1.1M"} {
		if got := tokens(n); got != want {
			t.Errorf("tokens(%d) = %q, want %q", n, got, want)
		}
	}
}

// The context is read for a session with something in it, and its parts
// without what is not there.
func TestContextUsage(t *testing.T) {
	s := composing(t)
	s.c.ContextStale, s.c.Workspace.BranchStale = true, false
	if cmds := s.follow(); len(cmds) != 0 {
		t.Errorf("an empty session asked for %+v", cmds)
	}
	s.c.Entries = append(s.c.Entries, &client.Entry{Role: client.User, Text: "hi"})
	cmds := s.follow()
	if len(cmds) != 1 || cmds[0].Method != proto.MethodContextUsage {
		t.Fatalf("asked for %+v", cmds)
	}
	if again := s.follow(); len(again) != 0 {
		t.Errorf("asked again: %+v", again)
	}
	if u := s.contextUsage(); u.Used != "" || u.Limit != "" || len(u.Parts) != 0 {
		t.Errorf("before it is known: %+v", u)
	}
	s.c.Context = &proto.ContextUsage{Window: 200_000, Used: 50_000, System: 5000, Tools: 15_000, Messages: 30_000, CompactAt: 170_000}
	u := s.contextUsage()
	if u.Used != "50K" || u.Limit != "200K" || len(u.Parts) != 3 || u.Parts[0].ID != "messages" || u.Parts[0].Share != .15 || !u.CanCompact || u.Note == "" {
		t.Errorf("%+v", u)
	}
	if got := s.current(*s.c.Current); got.Context != .25 {
		t.Errorf("context %v", got.Context)
	}
}
