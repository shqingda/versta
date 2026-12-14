package host

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestStratumReadOnlyImportAndLegacyNotes(t *testing.T) {
	ctx := context.Background()
	oldPath := filepath.Join(t.TempDir(), "stratum.db")
	oldDB, err := sql.Open("sqlite", oldPath)
	if err != nil {
		t.Fatal(err)
	}
	_, err = oldDB.Exec(`
		CREATE TABLE sessions (id TEXT PRIMARY KEY, title TEXT, cwd TEXT, account TEXT, model TEXT, effort TEXT, mode TEXT, parent_id TEXT, created_at INTEGER, updated_at INTEGER);
		CREATE TABLE events (session_id TEXT, seq INTEGER, type TEXT, data BLOB, at INTEGER, PRIMARY KEY (session_id, seq));
		CREATE TABLE settings (key TEXT PRIMARY KEY, value BLOB);
	`)
	if err != nil {
		t.Fatal(err)
	}
	msgBytes, _ := json.Marshal(proto.Text(proto.User, "hello from stratum"))
	_, err = oldDB.Exec(`INSERT INTO sessions VALUES('old-1','Stratum Chat','/tmp/proj','','','','ask','',1000,2000)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = oldDB.Exec(`INSERT INTO events VALUES('old-1',1,'message',?,2000)`, msgBytes)
	if err != nil {
		t.Fatal(err)
	}
	_, err = oldDB.Exec(`INSERT INTO settings VALUES('draft:old-1',?)`, []byte("unsent stratum draft"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = oldDB.Exec(`INSERT INTO settings VALUES('note:p1:n1',?)`, []byte(`{"title":"Architecture","text":"Keep it simple","updatedAt":3000}`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = oldDB.Exec(`INSERT INTO settings VALUES('note:p1:bad',?)`, []byte(`not-json-raw`))
	if err != nil {
		t.Fatal(err)
	}
	oldDB.Close()

	// List Stratum sessions read-only.
	sessions, err := ListStratumSessions(ctx, oldPath)
	if err != nil || len(sessions) != 1 || sessions[0].ID != "old-1" || sessions[0].Events != 1 {
		t.Fatalf("ListStratumSessions: %+v, %v", sessions, err)
	}

	// Import into fresh Versta store as a new session.
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	h := &Host{Store: st}
	imported, err := h.ImportStratumSession(ctx, oldPath, "old-1", "/tmp/new-proj")
	if err != nil {
		t.Fatalf("ImportStratumSession: %v", err)
	}
	if imported.ID == "old-1" || imported.Title != "Stratum Chat" || imported.Cwd != "/tmp/new-proj" {
		t.Fatalf("unexpected imported session: %+v", imported)
	}
	draft := h.Draft(ctx, imported.ID)
	if draft != "unsent stratum draft" {
		t.Fatalf("expected restored draft, got %q", draft)
	}
	seed, _ := st.Setting(ctx, store.HistorySeedKey(imported.ID))
	if !strings.Contains(string(seed), "hello from stratum") {
		t.Fatalf("expected history seed, got %q", seed)
	}

	// Read legacy notes + drafts without mutating source DB.
	notes, err := ReadLegacyNotesFromDB(ctx, oldPath)
	if err != nil || len(notes) != 3 {
		t.Fatalf("ReadLegacyNotesFromDB: %+v, %v", notes, err)
	}
	if notes[0].Title != "Architecture" || notes[0].Malformed || notes[0].ProjectID != "p1" {
		t.Fatalf("unexpected first note: %+v", notes[0])
	}
	foundMalformed := false
	for _, n := range notes {
		if n.Key == "note:p1:bad" && n.Malformed && n.Raw == "not-json-raw" {
			foundMalformed = true
		}
	}
	if !foundMalformed {
		t.Fatalf("expected malformed raw note to remain exportable: %+v", notes)
	}

	// Chunked export preserves exact text when concatenated.
	big := strings.Repeat("你好世界-note-", 300)
	parts, err := ChunkLegacyNoteExport("rescue", big, "json", 1200)
	if err != nil || len(parts) < 2 {
		t.Fatalf("ChunkLegacyNoteExport: %d parts, err=%v", len(parts), err)
	}
	var rebuilt strings.Builder
	for _, p := range parts {
		var env struct {
			Format string `json:"format"`
			Text   string `json:"text"`
		}
		if err := json.Unmarshal([]byte(p.Text), &env); err != nil || env.Format != "versta-legacy-notes-part" {
			t.Fatalf("bad json part %s: %v", p.Name, err)
		}
		rebuilt.WriteString(env.Text)
	}
	if rebuilt.String() != big {
		t.Fatalf("rebuilt text mismatch: got %d bytes, want %d", rebuilt.Len(), len(big))
	}
}
