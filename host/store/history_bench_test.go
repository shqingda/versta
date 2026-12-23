package store

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/proto"
)

// longHistory is 300 sessions of 200 messages and one, "long", of 20,000.
func longHistory(b *testing.B) *Store {
	b.Helper()
	ctx := context.Background()
	s, err := Open(filepath.Join(b.TempDir(), "versta.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { s.Close() })
	add := func(id string, n int) {
		if err := s.CreateSession(ctx, Session{ID: id, Cwd: "/work"}); err != nil {
			b.Fatal(err)
		}
		// One transaction: Append's own would take minutes here.
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			b.Fatal(err)
		}
		defer tx.Rollback()
		for i := range n {
			text := fmt.Sprintf("第 %d 条：修改 parser_%d.go 里的边界判断，运行测试确认结果，然后整理说明。The quick brown fox checks module %d again.", i, i%97, i%31)
			if i == n/2 {
				text += " needle 罕见"
			}
			data, _ := json.Marshal(proto.Text(proto.Assistant, text))
			seq := int64(i + 1)
			if _, err := tx.ExecContext(ctx, `INSERT INTO events(session_id,seq,type,data,at) VALUES (?,?,?,?,?)`, id, seq, MessageEvent, data, i); err != nil {
				b.Fatal(err)
			}
			if err := indexMessage(ctx, tx, id, seq, data); err != nil {
				b.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			b.Fatal(err)
		}
	}
	for i := range 300 {
		add(fmt.Sprintf("s%d", i), 200)
	}
	add("long", 20000)
	return s
}

// BenchmarkLongHistory is what opening a long session and searching in many
// cost.
func BenchmarkLongHistory(b *testing.B) {
	s, ctx := longHistory(b), context.Background()
	b.Run("open", func(b *testing.B) {
		for b.Loop() {
			if evs, err := s.EventsBefore(ctx, "long", 1<<62, 501); err != nil || len(evs) != 501 {
				b.Fatal(len(evs), err)
			}
		}
	})
	for _, q := range []struct {
		name, text, session string
	}{
		{"rare", "needle", ""}, {"common", "parser", ""}, {"chinese", "边界判断", ""},
		{"multi-short", "测试 修改", ""}, {"mixed", "needle 罕见", ""},
		{"short", "测试", ""}, {"short-rare", "罕见", ""}, {"short-none", "没有", ""},
		{"in-session", "parser", "long"}, {"in-session-short", "测试", "long"},
	} {
		b.Run(q.name, func(b *testing.B) {
			for b.Loop() {
				limit := 20 // ⌘K
				if q.session != "" {
					limit = 2000 // ⌘F
				}
				if _, err := s.Search(ctx, q.text, q.session, limit); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
