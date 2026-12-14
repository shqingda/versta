package store

import (
	"context"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestSearchScopedAndOffset(t *testing.T) {
	ctx := context.Background()
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for _, s := range []Session{
		{ID: "s1", Cwd: "/proj/a"},
		{ID: "s2", Cwd: "/proj/b"},
	} {
		if err := st.CreateSession(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	appendMsg := func(sid, text string) {
		t.Helper()
		if _, err := st.Append(ctx, sid, MessageEvent, proto.Text(proto.User, text)); err != nil {
			t.Fatal(err)
		}
	}
	appendMsg("s1", "needle alpha one")
	appendMsg("s1", "needle alpha two")
	appendMsg("s1", "needle alpha three")
	appendMsg("s2", "needle alpha other project")

	scoped, err := st.SearchScoped(ctx, "needle", "", "/proj/a", 2, 0)
	if err != nil || len(scoped) != 2 {
		t.Fatalf("page 1: %+v, err=%v", scoped, err)
	}
	for _, h := range scoped {
		if h.SessionID != "s1" {
			t.Fatalf("leaked hit from other project: %+v", h)
		}
	}
	page2, err := st.SearchScoped(ctx, "needle", "", "/proj/a", 2, 2)
	if err != nil || len(page2) != 1 || page2[0].SessionID != "s1" {
		t.Fatalf("page 2: %+v, err=%v", page2, err)
	}
}
