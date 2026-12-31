package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func searchStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for _, id := range []string{"first", "second"} {
		if err := s.CreateSession(context.Background(), Session{ID: id, Cwd: "/workspace"}); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func searchAppend(t *testing.T, s *Store, id, typ string, message proto.Message) Event {
	t.Helper()
	event, err := s.Append(context.Background(), id, typ, message)
	if err != nil {
		t.Fatal(err)
	}
	return event
}

func searchHits(t *testing.T, s *Store, query, id string, want int) []SearchHit {
	t.Helper()
	hits, err := s.Search(context.Background(), query, id, 100)
	if err != nil || len(hits) != want {
		t.Fatalf("search %q in %q = %+v, want %d: %v", query, id, hits, want, err)
	}
	return hits
}

func TestSearchTextAndSyntax(t *testing.T) {
	s := searchStore(t)
	var version string
	if err := s.db.QueryRow(`SELECT sqlite_version()`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	t.Logf("SQLite %s supports FTS5 trigram", version)
	english := searchAppend(t, s, "first", MessageEvent, proto.Text(proto.User, "A distinctive English message about astronomy."))
	searchAppend(t, s, "second", MessageEvent, proto.Text(proto.Assistant, "This astronomy reply belongs to another session."))
	searchAppend(t, s, "first", MessageEvent, proto.Text(proto.Assistant, "中文消息可以使用历史分页和全文检索。"))
	hits := searchHits(t, s, "astronomy", "first", 1)
	if hits[0].Seq != english.Seq || hits[0].SessionID != "first" || hits[0].Role != "user" || !hits[0].At.Equal(time.UnixMilli(english.At.UnixMilli())) || !strings.Contains(hits[0].Snippet, "[astronomy]") {
		t.Fatalf("search metadata/snippet: %+v", hits[0])
	}
	searchHits(t, s, "astronomy", "", 2)
	searchHits(t, s, "历史分页", "first", 1)
	searchHits(t, s, "全文检索", "", 1)
	if short := searchHits(t, s, "中文", "", 1); short[0].Snippet != "[中文]消息可以使用历史分页和全文检索。" {
		t.Fatalf("short snippet %q", short[0].Snippet)
	}
	searchHits(t, s, "%", "", 0)
	searchHits(t, s, " \t\n", "", 0)
	searchHits(t, s, "astronomy", "missing", 0)
	for _, query := range []string{"hello-world", "c++", "path/to/file.go", "sqlite:token", `quote"inside`, `"unterminated`} {
		searchAppend(t, s, "second", MessageEvent, proto.Text(proto.User, "Literal query example: "+query+" here."))
		searchHits(t, s, query, "second", 1)
	}
	for _, query := range []string{"*", "\"", "AND", "NEAR(", "{unknown}:needle", "\x00", "foo\x00bar"} {
		searchHits(t, s, query, "first", 0)
	}
	if hits, err := s.Search(context.Background(), "astronomy", "", 1); err != nil || len(hits) != 1 {
		t.Fatalf("limit: %+v %v", hits, err)
	}
}

func TestSearchExcludesToolAndNonTextData(t *testing.T) {
	s := searchStore(t)
	message := proto.Message{Role: proto.Assistant, Parts: []proto.Part{
		{Text: "Visible narrative."},
		{ToolCall: &proto.ToolCall{ID: "call", Name: "toolonlysecret", Args: json.RawMessage(`{"value":"argumentonlysecret"}`)}},
		{ToolResult: &proto.ToolResult{CallID: "call", Content: "resultonlysecret"}},
		{Thinking: &proto.Thinking{Text: "reasoningonlysecret"}},
	}}
	searchAppend(t, s, "first", MessageEvent, message)
	searchAppend(t, s, "first", MessageEvent, proto.Message{Role: proto.User, Parts: message.Parts[1:]})
	searchAppend(t, s, "first", "note", proto.Text(proto.User, "eventonlysecret"))
	searchHits(t, s, "narrative", "", 1)
	for _, query := range []string{"toolonlysecret", "argumentonlysecret", "resultonlysecret", "reasoningonlysecret", "eventonlysecret"} {
		searchHits(t, s, query, "", 0)
	}
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM message_search`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("non-text messages indexed: %d %v", count, err)
	}
}

func TestSearchRankAndTime(t *testing.T) {
	s := searchStore(t)
	old := searchAppend(t, s, "first", MessageEvent, proto.Text(proto.User, "needle "+strings.Repeat("other ", 40)))
	newer := searchAppend(t, s, "second", MessageEvent, proto.Text(proto.User, "needle "+strings.Repeat("other ", 40)))
	best := searchAppend(t, s, "first", MessageEvent, proto.Text(proto.User, "needle needle needle"))
	for i, event := range []Event{best, old, newer} {
		if _, err := s.db.Exec(`UPDATE events SET at=? WHERE session_id=? AND seq=?`, i+1, event.SessionID, event.Seq); err != nil {
			t.Fatal(err)
		}
	}
	hits := searchHits(t, s, "needle", "", 3)
	for i, want := range []Event{best, newer, old} {
		if hits[i].SessionID != want.SessionID || hits[i].Seq != want.Seq {
			t.Fatalf("relevance/time order: %+v", hits)
		}
	}
}

func TestSearchAppendDeleteTransactions(t *testing.T) {
	ctx := context.Background()
	s := searchStore(t)
	if _, err := s.db.Exec(`CREATE TRIGGER fail_update BEFORE UPDATE ON sessions BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, "first", MessageEvent, proto.Text(proto.User, "rollbackappend")); err == nil {
		t.Fatal("injected append failure was ignored")
	}
	searchHits(t, s, "rollbackappend", "", 0)
	if revision, err := s.Revision(ctx, "first"); err != nil || revision != 0 {
		t.Fatalf("failed append left event: %d %v", revision, err)
	}
	if _, err := s.db.Exec(`DROP TRIGGER fail_update`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, "first", MessageEvent, map[string]any{"parts": "invalid"}); err == nil {
		t.Fatal("invalid message indexed")
	}
	if revision, err := s.Revision(ctx, "first"); err != nil || revision != 0 {
		t.Fatalf("invalid message left event: %d %v", revision, err)
	}
	searchAppend(t, s, "first", MessageEvent, proto.Text(proto.User, "deletionmarker"))
	searchAppend(t, s, "second", MessageEvent, proto.Text(proto.User, "deletionmarker"))
	if _, err := s.db.Exec(`CREATE TRIGGER fail_delete BEFORE DELETE ON sessions BEGIN SELECT RAISE(ABORT,'test failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(ctx, "first"); err == nil {
		t.Fatal("injected deletion failure was ignored")
	}
	searchHits(t, s, "deletionmarker", "first", 1)
	if _, err := s.db.Exec(`DROP TRIGGER fail_delete`); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteSession(ctx, "first"); err != nil {
		t.Fatal(err)
	}
	searchHits(t, s, "deletionmarker", "first", 0)
	searchHits(t, s, "deletionmarker", "", 1)
	var count int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM message_search WHERE session_id='first'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("deleted session left index entries: %d %v", count, err)
	}
}

func legacySearchDB(t *testing.T, malformed bool) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(schema + `PRAGMA user_version=1; INSERT INTO sessions(id,cwd,created_at,updated_at) VALUES ('legacy','/w',1,1);`); err != nil {
		t.Fatal(err)
	}
	message, err := json.Marshal(proto.Text(proto.User, "migratedmessage 中文历史分页"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO events(session_id,seq,type,data,at) VALUES ('legacy',1,'message',?,1)`, message); err != nil {
		t.Fatal(err)
	}
	data := `{"role":"assistant","parts":[{"toolResult":{"callId":"c","content":"migrationtoolsecret"}}]}`
	if malformed {
		data = `{"parts":42}`
	}
	if _, err := db.Exec(`INSERT INTO events(session_id,seq,type,data,at) VALUES ('legacy',2,'message',?,2)`, []byte(data)); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSearchMigration(t *testing.T) {
	path := legacySearchDB(t, false)
	for i := 0; i < 2; i++ {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		searchHits(t, s, "migratedmessage", "", 1)
		searchHits(t, s, "历史分页", "", 1)
		searchHits(t, s, "migrationtoolsecret", "", 0)
		var version, count int
		if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 2 {
			t.Fatalf("schema version: %d %v", version, err)
		}
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM message_search`).Scan(&count); err != nil || count != 1 {
			t.Fatalf("backfill repeated: %d %v", count, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version=3`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 3 {
		t.Fatalf("open downgraded version: %d %v", version, err)
	}
}

func TestSearchMigrationRollback(t *testing.T) {
	path := legacySearchDB(t, true)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.WaitSearchReady(context.Background()); err == nil {
		s.Close()
		t.Fatal("malformed legacy message silently ignored")
	}
	s.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version, tables, events int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 1 {
		t.Fatalf("failed migration changed version: %d %v", version, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name='message_search'`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("failed migration left partial index: %d %v", tables, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM events`).Scan(&events); err != nil || events != 2 {
		t.Fatalf("migration lost source events: %d %v", events, err)
	}
}

func TestUpgradeRetryPreservesDraftAndQueue(t *testing.T) {
	ctx := t.Context()
	path := legacySearchDB(t, false)
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// A conflicting index table interrupts backfill. Only the injected
	// collision is removed between launches.
	if _, err := legacy.Exec(`CREATE TABLE message_search (blocked INTEGER);
		UPDATE sessions SET title='original' WHERE id='legacy';
		INSERT INTO settings(key,value) VALUES (?,?)`, DraftKey("legacy"), []byte("draft")); err != nil {
		t.Fatal(err)
	}
	if err := (&Store{db: legacy}).Enqueue(ctx, "legacy", PendingPrompt{ID: "q", CommandID: "once", Text: "next"}); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	for attempt := range 3 {
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		err = db.WaitSearchReady(ctx)
		if (err != nil) != (attempt == 0) {
			t.Fatalf("attempt %d: migration returned %v", attempt, err)
		}
		if s, err := db.GetSession(ctx, "legacy"); err != nil || s.Title != "original" {
			t.Fatalf("attempt %d: lost title: %v", attempt, err)
		}
		if draft, _, err := db.DraftSnapshot(ctx, "legacy"); err != nil || draft != "draft" {
			t.Fatalf("attempt %d: lost draft: %v", attempt, err)
		}
		if q, err := db.PendingPrompts(ctx, "legacy"); err != nil || len(q) != 1 || q[0].CommandID != "once" || q[0].Text != "next" {
			t.Fatalf("attempt %d: lost or duplicated queued prompt: %v", attempt, err)
		}
		if attempt == 0 {
			if _, err := db.db.Exec("DROP TABLE message_search"); err != nil {
				t.Fatal(err)
			}
		} else {
			searchHits(t, db, "migratedmessage", "", 1)
			searchHits(t, db, "migrationtoolsecret", "", 0)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenTurnSessions(t *testing.T) {
	s := searchStore(t)
	ctx := context.Background()
	if _, err := s.Append(ctx, "first", "turn.start", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, "second", "turn.start", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Append(ctx, "second", "turn.end", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	ids, err := s.OpenTurnSessions(ctx, "turn.start", "turn.end")
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "first" {
		t.Fatalf("OpenTurnSessions = %v, want [first]", ids)
	}
}

func TestShortKeywords(t *testing.T) {
	s := searchStore(t)
	for _, id := range []string{"first", "second"} {
		searchAppend(t, s, id, MessageEvent, proto.Text(proto.User, "go test 报错 修复 100%"))
	}
	searchAppend(t, s, "first", MessageEvent, proto.Text(proto.User, "test 修复"))
	for _, q := range []string{"报错 修复", "修复 报错", "test 报错", "go test", "% 报错"} {
		searchHits(t, s, q, "", 2)
		searchHits(t, s, q, "first", 1)
	}
	searchHits(t, s, "_ 修复", "", 0)
	searchHits(t, s, "test 未知", "", 0)
	for i := 0; i < 2; i++ {
		h, e := s.SearchScoped(context.Background(), "报错 修复", "", "/workspace", 1, i)
		if e != nil || len(h) != 1 || h[0].SessionID != searchHits(t, s, "报错 修复", "", 2)[i].SessionID {
			t.Fatal(h, e)
		}
	}
}
