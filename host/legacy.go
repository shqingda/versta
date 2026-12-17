package host

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// LegacySession summarizes a session found in a read-only Stratum SQLite file.
type LegacySession struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Cwd     string    `json:"cwd"`
	Updated time.Time `json:"updated"`
	Events  int       `json:"events"`
}

// LegacyNote is a read-only rescued project note or draft from SQLite settings.
type LegacyNote struct {
	Source    string `json:"source"`
	Key       string `json:"key"`
	ProjectID string `json:"projectId,omitempty"`
	Title     string `json:"title"`
	Text      string `json:"text"`
	Raw       string `json:"raw"`
	Malformed bool   `json:"malformed,omitempty"`
	UpdatedAt int64  `json:"updatedAt,omitempty"`
}

// ExportedPart is one file produced by chunked legacy note export.
type ExportedPart struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

func openReadOnlySQLite(path string) (*sql.DB, error) {
	if path == "" {
		return nil, errors.New("empty database path")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// ListStratumSessions opens a Stratum SQLite file read-only and lists its sessions.
func ListStratumSessions(ctx context.Context, dbPath string) ([]LegacySession, error) {
	db, err := openReadOnlySQLite(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `
		SELECT s.id, s.title, s.cwd, s.updated_at,
		       (SELECT count(*) FROM events e WHERE e.session_id = s.id)
		FROM sessions s
		ORDER BY s.updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LegacySession
	for rows.Next() {
		var s LegacySession
		var ms int64
		if err := rows.Scan(&s.ID, &s.Title, &s.Cwd, &ms, &s.Events); err != nil {
			return nil, err
		}
		s.Updated = time.UnixMilli(ms)
		out = append(out, s)
	}
	return out, rows.Err()
}

// ImportStratumSession reads one session from a Stratum SQLite file read-only
// and restores it into h as a new session. Never mutates the source DB, and
// never carries over approvals, pending queue items, or credentials.
func (h *Host) ImportStratumSession(ctx context.Context, dbPath, sessionID, targetCwd string) (proto.Session, error) {
	db, err := openReadOnlySQLite(dbPath)
	if err != nil {
		return proto.Session{}, err
	}
	defer db.Close()

	var title, cwd string
	if err := db.QueryRowContext(ctx, `SELECT title, cwd FROM sessions WHERE id=?`, sessionID).Scan(&title, &cwd); err != nil {
		return proto.Session{}, err
	}
	if targetCwd == "" {
		targetCwd = cwd
	}
	b := store.Backup{
		Format: store.BackupFormat,
		Title:  title,
	}
	var draft []byte
	if err := db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key=?`, store.DraftKey(sessionID)).Scan(&draft); err == nil {
		b.Draft = string(draft)
	}
	rows, err := db.QueryContext(ctx, `SELECT type, data, at FROM events WHERE session_id=? ORDER BY seq`, sessionID)
	if err != nil {
		return proto.Session{}, err
	}
	defer rows.Close()
	var history strings.Builder
	for rows.Next() {
		var typ string
		var data []byte
		var at int64
		if err := rows.Scan(&typ, &data, &at); err != nil {
			return proto.Session{}, err
		}
		// Only import safe display events (messages and turns).
		if typ != store.MessageEvent && typ != proto.EventTurnStart && typ != proto.EventTurnEnd {
			continue
		}
		b.Events = append(b.Events, store.Event{Type: typ, Data: data, At: time.UnixMilli(at)})
		if typ == store.MessageEvent {
			var m proto.Message
			if json.Unmarshal(data, &m) == nil {
				if plain := strings.TrimSpace(m.PlainText()); plain != "" {
					fmt.Fprintf(&history, "%s: %s\n", m.Role, plain)
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return proto.Session{}, err
	}
	seed := []rune(history.String())
	b.HistorySeed = string(seed[max(0, len(seed)-32000):])
	id := NewID()
	if err = h.Store.Restore(ctx, id, targetCwd, b); err != nil {
		return proto.Session{}, err
	}
	x, err := h.Session(ctx, id)
	if err != nil {
		return proto.Session{}, err
	}
	return h.SessionProto(ctx, x), nil
}

// ReadLegacyNotesFromDB reads retained Electron project notes (key LIKE 'note:%')
// and saved drafts (key LIKE 'draft:%') from a SQLite file without modifying it.
func ReadLegacyNotesFromDB(ctx context.Context, dbPath string) ([]LegacyNote, error) {
	db, err := openReadOnlySQLite(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.QueryContext(ctx, `SELECT key, value FROM settings WHERE key LIKE 'note:%' OR key LIKE 'draft:%' ORDER BY key`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	base := filepath.Base(dbPath)
	var out []LegacyNote
	for rows.Next() {
		var key string
		var val []byte
		if err := rows.Scan(&key, &val); err != nil {
			return nil, err
		}
		raw := string(val)
		note := LegacyNote{
			Source: base + " · " + key,
			Key:    key,
			Title:  key,
			Text:   raw,
			Raw:    raw,
		}
		if strings.HasPrefix(key, "note:") {
			parts := strings.SplitN(key, ":", 3)
			if len(parts) >= 2 {
				note.ProjectID = parts[1]
			}
			var parsed struct {
				Title     string `json:"title"`
				Text      string `json:"text"`
				UpdatedAt int64  `json:"updatedAt"`
			}
			if err := json.Unmarshal(val, &parsed); err == nil && (parsed.Title != "" || parsed.Text != "") {
				if parsed.Title != "" {
					note.Title = parsed.Title
				}
				note.Text = parsed.Text
				note.UpdatedAt = parsed.UpdatedAt
			} else {
				note.Malformed = true
			}
		}
		out = append(out, note)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].Key < out[j].Key
	})
	return out, rows.Err()
}

// ChunkLegacyNoteExport splits an export into parts that each fit within limit bytes.
// For JSON, each part is wrapped in a versta-legacy-notes-part envelope whose text
// fields concatenate back to the original export.
func ChunkLegacyNoteExport(name, text, ext string, limit int) ([]ExportedPart, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return nil, errors.New("invalid export name")
	}
	if ext != "json" && ext != "md" {
		return nil, fmt.Errorf("unsupported export extension %q", ext)
	}
	if limit <= 0 {
		limit = 20 << 20
	}
	if len(text) <= limit {
		return []ExportedPart{{Name: name + "." + ext, Text: text}}, nil
	}
	if limit < 1024 {
		return nil, errors.New("export size limit is too small")
	}
	// JSON escaping can expand UTF-8 bytes up to 6x; reserve room for envelope.
	maxChunk := (limit - 512) / 6
	if ext == "md" {
		maxChunk = limit
	}
	var chunks []string
	for len(text) > 0 {
		end := min(len(text), maxChunk)
		for end > 0 && end < len(text) && !utf8.RuneStart(text[end]) {
			end--
		}
		if end == 0 {
			_, size := utf8.DecodeRuneInString(text)
			end = size
		}
		chunks = append(chunks, text[:end])
		text = text[end:]
	}
	out := make([]ExportedPart, len(chunks))
	for i, chunk := range chunks {
		partName := fmt.Sprintf("%s.part-%d-of-%d.%s", name, i+1, len(chunks), ext)
		body := chunk
		if ext == "json" {
			b, err := json.Marshal(struct {
				Format string `json:"format"`
				Part   int    `json:"part"`
				Parts  int    `json:"parts"`
				Text   string `json:"text"`
			}{
				Format: "versta-legacy-notes-part",
				Part:   i + 1,
				Parts:  len(chunks),
				Text:   chunk,
			})
			if err != nil {
				return nil, err
			}
			body = string(b)
		}
		out[i] = ExportedPart{Name: partName, Text: body}
	}
	return out, nil
}
