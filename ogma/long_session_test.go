package ogma_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
	"github.com/shqingda/versta/view"
)

// TestLongSession opens a session of 2,500 turns and goes to its first
// message, with -v saying how long each took.
func TestLongSession(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	work := t.TempDir()
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	const turns = 2500
	for id, n := range map[string]int{"short": 2, "long": turns} {
		if err := st.CreateSession(ctx, store.Session{ID: id, Title: id, Cwd: work}); err != nil {
			t.Fatal(err)
		}
		add := func(typ string, v any) {
			if _, err := st.Append(ctx, id, typ, v); err != nil {
				t.Fatal(err)
			}
		}
		for i := range n {
			add(proto.EventTurnStart, proto.TurnStart{})
			add(store.MessageEvent, proto.Text(proto.User, fmt.Sprintf("第 %d 条请求，检查 parser.go", i)))
			add(store.MessageEvent, proto.Text(proto.Assistant, fmt.Sprintf("第 %d 次处理：\n\n- 读了 `parser.go`\n- 改了边界判断\n\n```go\nif n < %d { return nil }\n```\n", i, i)))
			add(proto.EventTurnEnd, proto.TurnEnd{})
		}
	}
	srv := ogma.New(ogma.Options{Store: st, Command: cmd, Home: home, Cwd: work, UserDir: t.TempDir(), ExtraArgs: []string{"--provider", "fixture", "--model", "m"}})
	defer srv.Close()
	var mu sync.Mutex
	patches, size := 0, 0
	vs := view.NewStore(work, nil, func(p view.Patch) {
		b, _ := json.Marshal(p)
		mu.Lock()
		defer mu.Unlock()
		patches, size = patches+1, size+len(b)
	})
	go vs.Serve(ctx, srv)
	svc := view.NewService(vs)
	waitUntil(t, 15*time.Second, "view connected", func() bool { return vs.Snapshot().App.Connection == view.ConnReady })

	measure := func(what string, do func() error, done func(view.View) bool) {
		t.Helper()
		mu.Lock()
		patches, size = 0, 0
		mu.Unlock()
		start := time.Now()
		if err := do(); err != nil {
			t.Fatal(err)
		}
		for !done(vs.Snapshot()) {
			if time.Since(start) > 30*time.Second {
				t.Fatalf("%s: not done", what)
			}
			time.Sleep(time.Millisecond)
		}
		took := time.Since(start)
		time.Sleep(60 * time.Millisecond) // the last patch
		mu.Lock()
		defer mu.Unlock()
		t.Logf("%s: %v, %d patches of %d KB", what, took.Round(time.Millisecond), patches, size/1024)
	}
	shown := func(id string) func(view.View) bool {
		return func(v view.View) bool {
			return v.Current != nil && v.Current.ID == id && v.App.Connection == view.ConnReady && len(v.Items) > 0
		}
	}
	measure("short", func() error { return svc.OpenSession("short") }, shown("short"))
	measure("long", func() error { return svc.OpenSession("long") }, shown("long"))
	measure("back to short", func() error { return svc.OpenSession("short") }, shown("short"))
	measure("long again", func() error { return svc.OpenSession("long") }, shown("long"))
	measure("first message", func() error { return svc.RunPalette(ctx, "hit:2:long") }, func(v view.View) bool { return v.Current.JumpID != "" })
}
