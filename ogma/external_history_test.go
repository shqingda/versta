package ogma

import (
	"fmt"
	"strings"
	"testing"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func historyServer(t *testing.T) (*Server, store.Session, func(typ string, data any) int64) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	x := store.Session{ID: "s", Cwd: "/w", Engine: "codex"}
	if err := st.CreateSession(t.Context(), x); err != nil {
		t.Fatal(err)
	}
	return New(Options{Store: st}), x, func(typ string, data any) int64 {
		ev, err := st.Append(t.Context(), x.ID, typ, data)
		if err != nil {
			t.Fatal(err)
		}
		return ev.Seq
	}
}

// The transcript is the conversation's end, whatever page it is read from.
func TestExternalTranscript(t *testing.T) {
	s, x, add := historyServer(t)
	if got := s.externalTranscript(t.Context(), x.ID, 0, 0, 1000); got != "" {
		t.Fatalf("of nothing: %q", got)
	}
	var seqs []int64
	n := transcriptPage*2 + 5
	for i := range n {
		seqs = append(seqs, add(proto.EventMessage, proto.Text(proto.User, fmt.Sprintf("m%03d", i))))
		add(proto.EventMessage, proto.Text(proto.Assistant, " "))
	}
	all := strings.Split(s.externalTranscript(t.Context(), x.ID, 0, 0, 1<<20), "\n")
	if len(all) != n || all[0] != "user: m000" || all[n-1] != fmt.Sprintf("user: m%03d", n-1) {
		t.Fatalf("%d lines, %q … %q", len(all), all[0], all[len(all)-1])
	}
	// Each line is 11 bytes long.
	if got := s.externalTranscript(t.Context(), x.ID, 0, 0, 25); got != fmt.Sprintf("user: m%03d\nuser: m%03d", n-2, n-1) {
		t.Errorf("cut to %q", got)
	}
	if got := s.externalTranscript(t.Context(), x.ID, seqs[0], seqs[3], 1000); got != "user: m001\nuser: m002" {
		t.Errorf("between: %q", got)
	}
	add(proto.EventMessage, proto.Text(proto.User, strings.Repeat("前", 100)+"末尾"))
	if got := s.externalTranscript(t.Context(), x.ID, 0, 0, 80); !strings.HasPrefix(got, "user: ...前") || !strings.HasSuffix(got, "末尾") || len(got) > 80 {
		t.Errorf("the end of a long message: %q", got)
	}
}

// What a compaction replaced no longer counts.
func TestExternalContextUsageSinceCompaction(t *testing.T) {
	s, x, add := historyServer(t)
	add(proto.EventMessage, proto.Text(proto.User, strings.Repeat("old words ", 5000)))
	before := s.externalContextUsage(t.Context(), x)
	add(proto.EventCompaction, proto.Compaction{Summary: "short"})
	add(proto.EventMessage, proto.Text(proto.User, "new words"))
	got := s.externalContextUsage(t.Context(), x)
	if want := estimateTokens("short") + estimateTokens("new words"); got.Messages != want || before.Messages < 1000 {
		t.Errorf("messages take %d, want %d; before %d", got.Messages, want, before.Messages)
	}
}
