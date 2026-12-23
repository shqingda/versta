package store

import (
	"context"
	"strings"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestAuditSearch(t *testing.T) {
	ctx := context.Background()
	s := searchStore(t)
	searchAppend(t, s, "first", MessageEvent, proto.Text(
		proto.User,
		`C++ 编译时出现报错 测试 A:B 修复 100% _ \ hello-world path/to/file.go C# :8080 "quoted phrase"`,
	))
	searchAppend(t, s, "second", MessageEvent, proto.Text(
		proto.Assistant,
		"parser fails on path/to/file.go when compiling hello-world with 报错 :8080 and C#",
	))

	// Technical multi-word and punctuation queries (including non-adjacent terms).
	wantFirst := []string{
		"报错 C++",
		"报错 A:B",
		"报错 %",
		"报错 _",
		`报错 \`,
		"报错 修复",
		"编译时 修复",
		"编译时 hello-world",
		"测试 100%",
		`"quoted phrase"`,
	}
	for _, q := range wantFirst {
		hits, err := s.Search(ctx, q, "first", 20)
		if err != nil || len(hits) != 1 {
			t.Errorf("search %q in first: got %d hits, err=%v", q, len(hits), err)
		}
	}

	for _, q := range []string{
		"parser path/to/file.go",
		"报错 C#",
		"报错 :8080",
	} {
		hits, err := s.Search(ctx, q, "second", 20)
		if err != nil || len(hits) != 1 {
			t.Errorf("search %q in second: got %d hits, err=%v", q, len(hits), err)
		}
	}

	// Boolean queries (OR / AND / NOT) stay on FTS5 advanced path.
	if hits, err := s.Search(ctx, `"hello-world" OR "astronomy"`, "", 20); err != nil || len(hits) != 2 {
		t.Errorf("OR query: got %d hits, err=%v", len(hits), err)
	}
	if hits, err := s.Search(ctx, `"parser" AND "hello-world"`, "", 20); err != nil || len(hits) != 1 {
		t.Errorf("AND query: got %d hits, err=%v", len(hits), err)
	}
	if hits, err := s.Search(ctx, `"hello-world" NOT "parser"`, "", 20); err != nil || len(hits) != 1 || hits[0].SessionID != "first" {
		t.Errorf("NOT query: got %+v, err=%v", hits, err)
	}

	// No-match query returns 0 hits without error.
	if hits, err := s.Search(ctx, "完全不存在的技术关键词 xyz987", "", 20); err != nil || len(hits) != 0 {
		t.Errorf("no-match query: got %d hits, err=%v", len(hits), err)
	}

	// 1001 repeated terms deduplicate cleanly to 1 keyword.
	if _, err := s.Search(ctx, strings.Repeat("词 ", 1001), "", 1); err != nil {
		t.Fatalf("dedup 1001 repeated terms failed: %v", err)
	}

	// >256 distinct terms return an explicit keyword-limit error.
	terms := make([]string, 0, 257)
	for i := range 257 {
		terms = append(terms, string(rune(0x4e00+i)))
	}
	if _, err := s.Search(ctx, strings.Join(terms, " "), "", 1); err == nil {
		t.Fatal("expected keyword limit error for 257 distinct terms")
	}
}

func TestAuditPages(t *testing.T) {
	ctx := context.Background()
	s := searchStore(t)
	for i := range 31 {
		sid := []string{"first", "second"}[i%2]
		searchAppend(t, s, sid, MessageEvent, proto.Text(proto.User, "修复 parser 出现 报错"))
	}
	for _, q := range []string{"报错 修复", "parser 修复"} {
		all := searchHits(t, s, q, "", 31)
		seen := map[string]bool{}
		for offset := 0; offset < 31; offset += 3 {
			page, err := s.SearchScoped(ctx, q, "", "/workspace", 3, offset)
			wantLen := min(3, 31-offset)
			if err != nil || len(page) != wantLen {
				t.Fatalf("query %q offset %d: got %d hits (want %d), err=%v", q, offset, len(page), wantLen, err)
			}
			for j, hit := range page {
				want := all[offset+j]
				if hit.SessionID != want.SessionID || hit.Seq != want.Seq {
					t.Fatalf("query %q offset %d[%d]: got (%s,%d), want (%s,%d)", q, offset, j, hit.SessionID, hit.Seq, want.SessionID, want.Seq)
				}
				key := hit.SessionID + ":" + string(rune(hit.Seq))
				if seen[key] {
					t.Fatalf("query %q duplicate hit across pages: (%s,%d)", q, hit.SessionID, hit.Seq)
				}
				seen[key] = true
			}
		}
		if len(seen) != 31 {
			t.Fatalf("query %q saw %d unique hits, want 31", q, len(seen))
		}
	}
}

func TestDraftReplayIdentity(t *testing.T) {
	s := searchStore(t)
	ctx := t.Context()
	key := DraftKey("first")

	_, base, err := s.DraftSnapshot(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"w1", "w1", "w2"} {
		err := s.WriteDraft(ctx, key, []byte("same"), base, token)
		if (err == nil) != (token == "w1") {
			t.Fatalf("token %q: unexpected err=%v", token, err)
		}
	}
	_, next, err := s.DraftSnapshot(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteDraft(ctx, key, nil, next, "clear"); err != nil {
		t.Fatalf("clear with fresh base failed: %v", err)
	}
	if err := s.WriteDraft(ctx, key, []byte("same"), base, "w1"); err == nil {
		t.Fatal("late retry resurrected cleared draft")
	}
}

func TestWriteDraftEmptyWriteIDSecurityAndRevisionCleanup(t *testing.T) {
	s := searchStore(t)
	ctx := t.Context()
	key := DraftKey("first")

	// [H1] Case A: writeID == "" must NEVER bypass current != expected on matching content.
	_, emptyBase, err := s.DraftSnapshot(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	// Another window writes "same" without a token.
	if err := s.WriteDraft(ctx, key, []byte("same"), emptyBase, ""); err != nil {
		t.Fatalf("first window write failed: %v", err)
	}
	// Stale window with old emptyBase and writeID=="" writing identical content "same" MUST conflict.
	if err := s.WriteDraft(ctx, key, []byte("same"), emptyBase, ""); err == nil {
		t.Fatal("writeID==\"\" bypassed current!=expected on matching content")
	}

	// [H1] Case B: writeID == "" writing/clearing over a tokenized draft MUST delete revision:<key>.
	_, currentBase, err := s.DraftSnapshot(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WriteDraft(ctx, key, []byte("tokenized"), currentBase, "tok-1"); err != nil {
		t.Fatalf("tokenized write failed: %v", err)
	}
	_, tokBase, err := s.DraftSnapshot(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(tokBase, ":tok-1") {
		t.Fatalf("expected token suffix in base %q", tokBase)
	}
	// Untokenized write replaces draft and MUST clear revision:<key>.
	if err := s.WriteDraft(ctx, key, []byte("plain"), tokBase, ""); err != nil {
		t.Fatalf("untokenized overwrite failed: %v", err)
	}
	revRaw, err := s.Setting(ctx, "revision:"+key)
	if err != nil || len(revRaw) != 0 {
		t.Fatalf("stale revision token left after writeID==\"\" write: %q (%v)", revRaw, err)
	}
	_, plainBase, err := s.DraftSnapshot(ctx, "first")
	if err != nil {
		t.Fatal(err)
	}
	if want := proto.DraftBase([]byte("plain"), ""); plainBase != want {
		t.Fatalf("DraftSnapshot base = %q, want %q", plainBase, want)
	}
	// Subsequent save using proto.DraftBase("plain", "") succeeds cleanly.
	if err := s.WriteDraft(ctx, key, nil, wantBase("plain"), ""); err != nil {
		t.Fatalf("subsequent untokenized clear failed: %v", err)
	}
	if revRaw, err := s.Setting(ctx, "revision:"+key); err != nil || len(revRaw) != 0 {
		t.Fatalf("revision key present after clear: %q (%v)", revRaw, err)
	}
}

func wantBase(text string) string {
	return proto.DraftBase([]byte(text), "")
}
