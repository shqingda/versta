package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/modelcontextprotocol/go-sdk/oauthex"
)

type memTokens struct {
	mu sync.Mutex
	m  map[string][]byte
}

func (t *memTokens) Get(k string) ([]byte, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if b, ok := t.m[k]; ok {
		return b, nil
	}
	return nil, os.ErrNotExist
}
func (t *memTokens) Set(k string, b []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.m[k] = b
	return nil
}
func (t *memTokens) Delete(k string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.m, k)
	return nil
}

// oauthServer is an MCP server behind a bearer token, with its own small
// authorization server that registers clients and hands out one token.
func oauthServer(t *testing.T) string {
	const token = "secret-token"
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	base := srv.URL
	mux.HandleFunc("/.well-known/oauth-authorization-server", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{
			"issuer": base, "authorization_endpoint": base + "/authorize", "token_endpoint": base + "/token",
			"registration_endpoint": base + "/register", "response_types_supported": []string{"code"},
			"code_challenge_methods_supported": []string{"S256"},
		})
	})
	mux.HandleFunc("/register", func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		m["client_id"] = "client-1"
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(m)
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		u, _ := url.Parse(q.Get("redirect_uri"))
		v := url.Values{"code": {"code-1"}, "state": {q.Get("state")}}
		u.RawQuery = v.Encode()
		http.Redirect(w, r, u.String(), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": token, "token_type": "Bearer", "expires_in": 3600})
	})
	mux.Handle("/.well-known/oauth-protected-resource/mcp", auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource: base + "/mcp", AuthorizationServers: []string{base},
	}))
	s := sdk.NewServer(&sdk.Implementation{Name: "locked", Version: "1"}, nil)
	sdk.AddTool(s, &sdk.Tool{Name: "hello"}, func(ctx context.Context, r *sdk.CallToolRequest, a struct{}) (*sdk.CallToolResult, any, error) {
		return &sdk.CallToolResult{}, nil, nil
	})
	verify := func(ctx context.Context, tok string, r *http.Request) (*auth.TokenInfo, error) {
		if tok != token {
			return nil, auth.ErrInvalidToken
		}
		return &auth.TokenInfo{Expiration: time.Now().Add(time.Hour)}, nil
	}
	mux.Handle("/mcp", auth.RequireBearerToken(verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: base + "/.well-known/oauth-protected-resource/mcp",
	})(sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return s }, nil)))
	return base + "/mcp"
}

// A server that asks for a sign-in waits for one; the sign-in goes
// through the browser, and the token it gives is kept for next time.
func TestLogin(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "mcp.json")
	os.WriteFile(file, []byte(fmt.Sprintf(`{"mcpServers":{"locked":{"url":%q}}}`, oauthServer(t))), 0o644)
	tokens := &memTokens{m: map[string][]byte{}}
	// The browser follows the sign-in page back to Versta.
	opened := make(chan string, 1)
	browser := func(u string) error {
		opened <- u
		go func() {
			c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			r, err := c.Get(u)
			if err != nil {
				return
			}
			r.Body.Close()
			if loc := r.Header.Get("Location"); loc != "" {
				if r, err := http.Get(loc); err == nil {
					r.Body.Close()
				}
			}
		}()
		return nil
	}
	h := &Hub{UserFile: file, Tokens: tokens, OpenURL: browser}
	defer h.Close()
	wait := func(want string) Status {
		t.Helper()
		var st []Status
		for range 250 {
			st, _ = h.Status(dir)
			if st[0].State == want {
				return st[0]
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("waiting for %s: %+v", want, st[0])
		return Status{}
	}
	if !h.Retry(dir, "locked") {
		t.Fatal("connect")
	}
	wait("auth")
	if es := h.Endpoints(dir); len(es) != 0 {
		t.Fatalf("endpoints before the sign-in: %+v", es)
	}
	select {
	case <-opened:
		t.Fatal("opened the browser before the user asked")
	default:
	}
	if ok, err := h.Login(dir, "locked"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	select {
	case u := <-opened:
		if !strings.Contains(u, "/authorize") {
			t.Errorf("opened %s", u)
		}
	case <-time.After(5 * time.Second):
		st, _ := h.Status(dir)
		t.Fatalf("no sign-in page: %+v", st)
	}
	if st := wait("ok"); len(st.Tools) != 1 {
		t.Fatalf("status %+v", st)
	}
	if len(tokens.m) != 1 {
		t.Fatalf("kept %d tokens", len(tokens.m))
	}

	// A new hub connects with the kept token, without the browser.
	h2 := &Hub{UserFile: file, Tokens: tokens, OpenURL: func(string) error { t.Error("browser opened"); return nil }}
	defer h2.Close()
	h = h2
	wait("idle")
	if !h.Retry(dir, "locked") {
		t.Fatal("reconnect")
	}
	wait("ok")
	if es := h.Endpoints(dir); len(es) != 1 || es[0].Headers["Authorization"] != "Bearer secret-token" {
		t.Fatal("the agent does not get the sign-in")
	}
}

type noTokenReads struct {
	memTokens
	t *testing.T
}

func (n *noTokenReads) Get(string) ([]byte, error) {
	n.t.Error("passive MCP read requested a token")
	return nil, os.ErrNotExist
}

func TestA0MCPPassiveReads(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "mcp.json")
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("implicit MCP request") }))
	defer srv.Close()
	if err := os.WriteFile(file, []byte(fmt.Sprintf(`{"mcpServers":{"remote":{"url":%q},"local":{"command":"/usr/bin/false"}}}`, srv.URL)), 0600); err != nil {
		t.Fatal(err)
	}
	h := &Hub{UserFile: file, Tokens: &noTokenReads{t: t}}
	defer h.Close()
	for range 2 {
		sts, err := h.Status(dir)
		if err != nil || len(sts) != 2 || sts[0].State != "idle" || sts[1].State != "idle" {
			t.Fatal(sts, err)
		}
		if len(h.Resources(dir))+len(h.Prompts(dir))+len(h.Endpoints(dir)) != 0 {
			t.Fatal("unconnected server exposed")
		}
		if _, err := h.ReadResource(t.Context(), dir, "remote", "fixture"); err == nil {
			t.Fatal("inactive resource")
		}
		if _, err := h.GetPrompt(t.Context(), dir, "remote", "fixture", nil); err == nil {
			t.Fatal("inactive prompt")
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.conns) != 0 {
		t.Fatal("implicit connection")
	}
}
