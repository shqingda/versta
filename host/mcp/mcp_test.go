package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// TestMain is also the MCP server the tests start: the test binary run
// with VERSTA_TEST_MCP set serves an echo tool on stdio.
func TestMain(m *testing.M) {
	if os.Getenv("VERSTA_TEST_MCP") != "" {
		s := sdk.NewServer(&sdk.Implementation{Name: "echo", Version: "1"}, nil)
		type in struct {
			Text string `json:"text"`
		}
		sdk.AddTool(s, &sdk.Tool{Name: "echo", Description: "Says text back."}, func(ctx context.Context, r *sdk.CallToolRequest, a in) (*sdk.CallToolResult, any, error) {
			if a.Text == "fail" {
				return &sdk.CallToolResult{IsError: true, Content: []sdk.Content{&sdk.TextContent{Text: "it failed"}}}, nil, nil
			}
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "echo: " + a.Text}}}, nil, nil
		})
		s.AddResource(&sdk.Resource{URI: "note://today", Name: "today", Description: "A note"}, func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
			return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{URI: "note://today", Text: "hello resource"}}}, nil
		})
		s.AddPrompt(&sdk.Prompt{
			Name:        "greet",
			Description: "Greet someone",
			Arguments:   []*sdk.PromptArgument{{Name: "who", Required: true}},
		}, func(_ context.Context, r *sdk.GetPromptRequest) (*sdk.GetPromptResult, error) {
			return &sdk.GetPromptResult{Messages: []*sdk.PromptMessage{
				{Role: "user", Content: &sdk.TextContent{Text: "hello " + r.Params.Arguments["who"]}},
			}}, nil
		})
		s.Run(context.Background(), &sdk.StdioTransport{})
		return
	}
	os.Exit(m.Run())
}

func writeConfig(t *testing.T, path string, names ...string) {
	t.Helper()
	servers := map[string]Server{}
	for _, n := range names {
		servers[n] = Server{Command: os.Args[0], Env: map[string]string{"VERSTA_TEST_MCP": "1"}}
	}
	b, _ := json.Marshal(map[string]any{"mcpServers": servers})
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestHub(t *testing.T) {
	home, cwd := t.TempDir(), t.TempDir()
	writeConfig(t, filepath.Join(home, "mcp.json"), "echo")
	writeConfig(t, filepath.Join(cwd, ".mcp.json"), "repo", "echo")
	trusted := false
	h := &Hub{UserFile: filepath.Join(home, "mcp.json"), Trusted: func(string, Entry) bool { return trusted }}
	defer h.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	waitStatus := func(wantOK int) []Status {
		for i := 0; i < 200; i++ {
			sts, err := h.Status(cwd)
			if err != nil {
				t.Fatal(err)
			}
			okCount := 0
			for _, st := range sts {
				if st.State == "ok" {
					okCount++
				}
			}
			if okCount >= wantOK {
				return sts
			}
			time.Sleep(20 * time.Millisecond)
		}
		sts, _ := h.Status(cwd)
		t.Fatalf("timed out waiting for %d ok servers: %+v", wantOK, sts)
		return nil
	}

	if !h.Retry(cwd, "echo") {
		t.Fatal("connect echo")
	}
	sts := waitStatus(1)
	if len(sts) != 2 || sts[0].State != "ok" || sts[0].Tools[0] != "echo" || sts[1].Name != "repo" || sts[1].State != "untrusted" {
		t.Fatalf("%+v", sts)
	}
	// The agent is given only what may run, as an absolute command.
	if es := h.Endpoints(cwd); len(es) != 1 || es[0].Name != "echo" || !filepath.IsAbs(es[0].Command) {
		t.Fatalf("endpoints before trust: %+v", es)
	}
	trusted = true
	if !h.Retry(cwd, "repo") {
		t.Fatal("connect repo")
	}
	sts = waitStatus(2)
	if es := h.Endpoints(cwd); len(es) != 2 {
		t.Fatalf("endpoints after trust: %+v", es)
	}
	if len(sts) != 2 || sts[1].State != "ok" {
		t.Fatalf("trusted %+v", sts)
	}
	got := h.Resources(cwd)
	if len(got) != 2 || got[0].Server != "echo" || got[0].URI != "note://today" || got[0].Name != "today" {
		t.Fatalf("resources %+v", got)
	}
	body, err := h.ReadResource(ctx, cwd, "echo", "note://today")
	if err != nil || body != "hello resource" {
		t.Fatalf("read %q %v", body, err)
	}
	prompts := h.Prompts(cwd)
	if len(prompts) != 2 || prompts[0].Server != "echo" || prompts[0].Name != "greet" || len(prompts[0].Arguments) != 1 || prompts[0].Arguments[0] != "who" {
		t.Fatalf("prompts %+v", prompts)
	}
	pr, err := h.GetPrompt(ctx, cwd, "echo", "greet", []string{"Versta"})
	if err != nil || pr != "hello Versta" {
		t.Fatalf("get prompt %q %v", pr, err)
	}
}

func TestLoadBadFile(t *testing.T) {
	home := t.TempDir()
	os.WriteFile(filepath.Join(home, "mcp.json"), []byte("{"), 0o644)
	if _, err := Load(filepath.Join(home, "mcp.json"), t.TempDir()); err == nil {
		t.Fatal("no error")
	}
}

// Retry dials a failed server again, and knows only configured ones.
func TestRetry(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "mcp.json")
	os.WriteFile(file, []byte(`{"mcpServers":{"broken":{"command":"/no/such/server"}}}`), 0o644)
	h := &Hub{UserFile: file}
	defer h.Close()
	wait := func() Status {
		for i := 0; i < 100; i++ {
			st, _ := h.Status(dir)
			if st[0].State != "connecting" {
				return st[0]
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still connecting")
		return Status{}
	}
	if !h.Retry(dir, "broken") {
		t.Fatal("connect broken")
	}
	if st := wait(); st.State != "fail" {
		t.Fatalf("status %+v", st)
	}
	es, _ := h.entries(dir)
	current := func() *conn {
		h.mu.Lock()
		defer h.mu.Unlock()
		return h.conns[key(dir, es[0])]
	}
	before := current()
	if !h.Retry(dir, "broken") || h.Retry(dir, "nope") {
		t.Fatal("retry")
	}
	if st := wait(); st.State != "fail" || current() == before {
		t.Fatalf("status %+v, same connection %v", st, current() == before)
	}
}
