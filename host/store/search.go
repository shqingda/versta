package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shqingda/versta/proto"
	"modernc.org/sqlite"
)

const searchSchema = `CREATE VIRTUAL TABLE IF NOT EXISTS message_search USING fts5(
	session_id UNINDEXED, seq UNINDEXED, role UNINDEXED, text, tokenize='trigram'
);`

func (s *Store) runSearchMigration(ctx context.Context) {
	defer s.bgWG.Done()
	defer close(s.searchDone)
	err := migrateSearch(ctx, s.db)
	s.searchMu.Lock()
	s.searchErr = err
	if err == nil {
		s.searchReady.Store(true)
	}
	s.searchMu.Unlock()
}

// WaitSearchReady blocks until background FTS migration completes or ctx ends.
func (s *Store) WaitSearchReady(ctx context.Context) error {
	if s.searchReady.Load() {
		return nil
	}
	select {
	case <-s.searchDone:
		s.searchMu.Lock()
		err := s.searchErr
		s.searchMu.Unlock()
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func migrateSearch(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err := tx.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version >= 2 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, searchSchema); err != nil {
		return err
	}
	if err := backfillMessages(ctx, tx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `PRAGMA user_version=2`); err != nil {
		return err
	}
	return tx.Commit()
}

func backfillMessages(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `SELECT session_id,seq,data FROM events WHERE type=? ORDER BY session_id,seq`, MessageEvent)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var sessionID string
		var seq int64
		var data []byte
		if err := rows.Scan(&sessionID, &seq, &data); err != nil {
			return err
		}
		if err := indexMessage(ctx, tx, sessionID, seq, data); err != nil {
			return err
		}
	}
	return rows.Err()
}

func indexMessage(ctx context.Context, tx *sql.Tx, sessionID string, seq int64, data []byte) error {
	var message proto.Message
	if err := json.Unmarshal(data, &message); err != nil {
		return err
	}
	text := message.PlainText()
	if text == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO message_search(session_id,seq,role,text) VALUES (?,?,?,?)`, sessionID, seq, string(message.Role), text)
	return err
}

type SearchHit struct {
	SessionID string
	Seq       int64
	Role      string
	Snippet   string
	At        time.Time
}

// Search returns matching message text, ordered by relevance and newest
// first. Trigrams cannot match a query of fewer than three characters, as
// a two-character Chinese word: that one is looked for as a substring.
func (s *Store) Search(ctx context.Context, query, sessionID string, limit int) ([]SearchHit, error) {
	return s.SearchScoped(ctx, query, sessionID, "", limit, 0)
}

// SearchScoped searches messages with optional sessionID, project cwd scope,
// and offset cursor pagination.
func (s *Store) SearchScoped(ctx context.Context, query, sessionID, cwd string, limit, offset int) ([]SearchHit, error) {
	if err := s.WaitSearchReady(ctx); err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) == "" {
		return []SearchHit{}, nil
	}
	// FTS treats NUL as end-of-input even inside a quoted phrase.
	if strings.IndexByte(query, 0) >= 0 {
		return []SearchHit{}, nil
	}
	if limit <= 0 {
		limit = 500
	}
	limit = min(limit, 2000)
	if offset < 0 {
		offset = 0
	}
	if utf8.RuneCountInString(strings.TrimSpace(query)) < 3 {
		return s.searchShort(ctx, []string{strings.TrimSpace(query)}, sessionID, cwd, limit, offset)
	}
	// Trigram MATCH silently drops two-character tokens. Split plain keyword
	// lists only; leave quoted phrases, operators and column filters to FTS.
	if terms := strings.Fields(query); len(terms) > 1 && !advancedSearch(terms) {
		seen := map[string]bool{}
		var short, long []string
		for _, term := range terms {
			if seen[term] {
				continue
			}
			seen[term] = true
			if len(seen) > 256 {
				return nil, proto.Errorf("bad_request", "Search supports at most 256 distinct keywords")
			}
			if utf8.RuneCountInString(term) < 3 {
				short = append(short, term)
			} else {
				long = append(long, `"`+term+`"`)
			}
		}
		if len(long) == 0 {
			return s.searchShort(ctx, short, sessionID, cwd, limit, offset)
		}
		return s.search(ctx, strings.Join(long, " AND "), sessionID, cwd, limit, offset, short...)
	}
	hits, err := s.search(ctx, query, sessionID, cwd, limit, offset)
	var sqlErr *sqlite.Error
	if errors.As(err, &sqlErr) && sqlErr.Code() == 1 {
		// Quoting the complete expression makes punctuation and bad FTS syntax literal.
		return s.search(ctx, `"`+strings.ReplaceAll(query, `"`, `""`)+`"`, sessionID, cwd, limit, offset)
	}
	return hits, err
}

// Reserve FTS operators and actual column filters, not language names
// like C++ or literal identifiers such as A:B or :8080.
func advancedSearch(terms []string) bool {
	for _, term := range terms {
		switch term {
		case "OR", "AND", "NOT", "+":
			return true
		}
		if strings.ContainsAny(term, `"()*{}^`) {
			return true
		}
		if field, _, ok := strings.Cut(term, ":"); ok {
			switch strings.ToLower(strings.TrimPrefix(field, "-")) {
			case "text", "role", "seq", "session_id":
				return true
			}
		}
	}
	return false
}

func (s *Store) search(ctx context.Context, query, sessionID, cwd string, limit, offset int, short ...string) ([]SearchHit, error) {
	// Rank and cut first, then read the times of what is left: a common word
	// matches thousands of messages. Equal ranks go newest first.
	q := `SELECT h.session_id,h.seq,h.role,h.snip,e.at FROM (
		SELECT session_id,seq,role,snippet(message_search,3,'[',']','…',24) AS snip,rank AS score,rowid AS id
		FROM message_search WHERE message_search MATCH ?`
	args := []any{query}
	for _, term := range short {
		q += ` AND text LIKE ? ESCAPE '\'`
		args = append(args, likeKeyword(term))
	}
	if sessionID != "" {
		q += ` AND session_id=?`
		args = append(args, sessionID)
	}
	if cwd != "" {
		q += ` AND session_id IN (SELECT id FROM sessions WHERE cwd=?)`
		args = append(args, cwd)
	}
	q += ` ORDER BY rank,rowid DESC LIMIT ? OFFSET ?) h
		JOIN events e ON e.session_id=h.session_id AND e.seq=h.seq ORDER BY h.score,h.id DESC`
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []SearchHit{}
	for rows.Next() {
		var hit SearchHit
		var at int64
		if err := rows.Scan(&hit.SessionID, &hit.Seq, &hit.Role, &hit.Snippet, &at); err != nil {
			return nil, err
		}
		hit.At = time.UnixMilli(at)
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

var keywordEscape = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likeKeyword(term string) string { return "%" + keywordEscape.Replace(term) + "%" }

// searchShort requires every literal keyword, newest first.
func (s *Store) searchShort(ctx context.Context, terms []string, sessionID, cwd string, limit, offset int) ([]SearchHit, error) {
	q := `SELECT f.session_id,f.seq,f.role,f.text,e.at
		FROM message_search f JOIN events e ON e.session_id=f.session_id AND e.seq=f.seq`
	args := make([]any, 0, len(terms)+4)
	if cwd != "" {
		q += ` JOIN sessions s ON s.id=f.session_id`
	}
	q += ` WHERE 1`
	for _, term := range terms {
		q += ` AND f.text LIKE ? ESCAPE '\'`
		args = append(args, likeKeyword(term))
	}
	if sessionID != "" {
		q += ` AND f.session_id=?`
		args = append(args, sessionID)
	}
	if cwd != "" {
		q += ` AND s.cwd=?`
		args = append(args, cwd)
	}
	q += ` ORDER BY e.at DESC,f.session_id,f.seq DESC LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := []SearchHit{}
	for rows.Next() {
		var hit SearchHit
		var text string
		var at int64
		if err := rows.Scan(&hit.SessionID, &hit.Seq, &hit.Role, &text, &at); err != nil {
			return nil, err
		}
		hit.Snippet, hit.At = snippet(text, terms[0], 12), time.UnixMilli(at)
		hits = append(hits, hit)
	}
	return hits, rows.Err()
}

// snippet is text around the first match of query, bracketed as FTS
// snippets are, with about n characters on each side.
func snippet(text, query string, n int) string {
	i := strings.Index(strings.ToLower(text), strings.ToLower(query))
	if i < 0 || len(strings.ToLower(text)) != len(text) {
		return text
	}
	pre, hit, post := []rune(text[:i]), text[i:i+len(query)], []rune(text[i+len(query):])
	out := ""
	if len(pre) > n {
		out, pre = "…", pre[len(pre)-n:]
	}
	out += string(pre) + "[" + hit + "]"
	if len(post) > n*2 {
		return out + string(post[:n*2]) + "…"
	}
	return out + string(post)
}
