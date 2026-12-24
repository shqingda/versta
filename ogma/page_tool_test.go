package ogma

import (
	"bytes"
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shqingda/versta/host/mcp"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestPageTool(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st})
	defer s.Close()

	theirs := []mcp.Endpoint{{Name: "versta", Command: "mine"}}
	if got := s.withPageTool(theirs, "a", "/w"); len(got) != 1 || got[0].Command != "mine" {
		t.Errorf("the user's own server of the name is gone: %+v", got)
	}
	a, b := s.withPageTool(nil, "a", "/w")[0], s.withPageTool(nil, "b", "/w")[0]
	if again := s.withPageTool(nil, "a", "/moved")[0]; again.Headers["Authorization"] != a.Headers["Authorization"] || a.Headers["Authorization"] == b.Headers["Authorization"] {
		t.Error("a session keeps its key, which is no other's")
	}

	ask := func(method, params string, header ...string) (int, string) {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":7,"method":"` + method + `","params":` + params + `}`
		req, _ := http.NewRequest(http.MethodPost, a.URL, bytes.NewBufferString(body))
		req.Header.Set("Authorization", a.Headers["Authorization"])
		for i := 0; i < len(header); i += 2 {
			if header[i] == "Host" {
				req.Host = header[i+1]
			}
			req.Header.Set(header[i], header[i+1])
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out bytes.Buffer
		_, _ = out.ReadFrom(resp.Body)
		return resp.StatusCode, out.String()
	}
	for _, header := range [][]string{{"Authorization", "Bearer guess"}, {"Authorization", ""}, {"Origin", "https://evil.example"}, {"Host", "evil.example"}} {
		if code, _ := ask("tools/list", "{}", header...); code != http.StatusForbidden {
			t.Errorf("%v: %d", header, code)
		}
	}
	if _, got := ask("initialize", `{"protocolVersion":"2025-03-26"}`); !strings.Contains(got, `"2025-03-26"`) || !strings.Contains(got, `"id":7`) {
		t.Error(got)
	}
	if _, got := ask("tools/list", "{}"); !strings.Contains(got, `"name":"page"`) {
		t.Error(got)
	}
	const click = `{"name":"page","arguments":{"action":"click","ref":3}}`
	if _, got := ask("tools/call", click); !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "window is not running") {
		t.Errorf("without a window: %s", got)
	}

	defer s.host.Subscribe(func(e proto.Event) {
		var p proto.PageAsk
		if e.Type != proto.EventPageAsk || json.Unmarshal(e.Data, &p) != nil {
			return
		}
		if e.SessionID != "a" || p.Cwd != "/moved" || p.Action != "click" || p.Ref != 3 {
			t.Errorf("asked %+v", p)
		}
		s.pages.answer(proto.PageAnswer{ID: "another"}) // nobody waits for it
		s.pages.answer(proto.PageAnswer{ID: p.ID, Text: "after", Image: []byte("jpg")})
		s.pages.answer(proto.PageAnswer{ID: p.ID, Text: "twice"})
	})()
	if _, got := ask("tools/call", click); !strings.Contains(got, `"after"`) || !strings.Contains(got, `"data":"anBn"`) || strings.Contains(got, "isError") {
		t.Error(got)
	}
	if _, got := ask("tools/call", `{"name":"other"}`); !strings.Contains(got, "unknown tool") {
		t.Error(got)
	}
	if len(s.pages.waiting) != 0 {
		t.Error("calls are still waited for")
	}
}

func TestClaudePageTool(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st})
	defer s.Close()
	turn := &externalTurn{s: s, x: store.Session{ID: "a", Cwd: "/w"}}
	args := turn.claudeTools()
	if len(args) != 1 || !strings.HasPrefix(args[0], `--mcp-config={"mcpServers":{"versta":{`) || !slices.Equal(args, turn.claudeTools()) {
		t.Error(args) // the same each turn, or its process would not stay
	}
	turn.agent.Args = []string{"--mcp-config", "mine.json"}
	if args := turn.claudeTools(); args != nil {
		t.Error(args)
	}
}
