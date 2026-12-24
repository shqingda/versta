package view

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/host/pages"
	"github.com/shqingda/versta/proto"
)

func TestAgentAddress(t *testing.T) {
	var server pages.Server
	defer server.Close()
	dir := t.TempDir()
	s3Write(t, filepath.Join(dir, "a.html"), "<p>hi")
	s3Write(t, filepath.Join(dir, "a.txt"), "hi")
	site := httptest.NewServer(http.NotFoundHandler())
	defer site.Close()
	for _, ok := range []string{"a.html", "./a.html", filepath.Join(dir, "a.html"), pageURL(filepath.Join(dir, "a.html")), site.URL + "/x", strings.TrimPrefix(site.URL, "http://")} {
		if got, err := agentAddress(&server, dir, ok); err != nil || !OnThisMachine(got) {
			t.Errorf("%s: %q %v", ok, got, err)
		}
	}
	for target, want := range map[string]string{
		"": "needs a target", "b.html": "no file", "a.txt": "not an HTML", "../a.html": "outside", "/etc/a.html": "outside",
		"https://example.com/": "this machine", "http://localhost.example.com/": "this machine", "ftp://localhost/": "this machine", "localhost:1/": "Nothing answers",
	} {
		if got, err := agentAddress(&server, dir, target); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %q %v", target, got, err)
		}
	}
	for _, away := range []string{"https://example.com", "file:///etc/passwd", "http://127.0.0.1.example.com", "javascript:1"} {
		if OnThisMachine(away) {
			t.Errorf("%s is on this machine", away)
		}
	}
}

func TestAgentStep(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	defer s.ClosePages()
	p := &fakePane{agent: AgentPage{State: json.RawMessage(`{"title":"Plans","url":"http://localhost:1/","text":"[1] button \"Buy\"","width":390,"height":816,"full":2000,"wide":40,"status":500}`), Errors: []string{"boom\n at x"}}}
	got := s.agentStep(p, proto.PageAsk{SessionID: "a", PageStep: proto.PageStep{Action: "click", Ref: 1}})
	for _, want := range []string{"Plans — http://localhost:1/", "390×816, page 2000 high", "40 wider than the window", "answered 500", "- boom at x", `[1] button "Buy"`} {
		if !strings.Contains(got.Text, want) {
			t.Errorf("%q is not in %q", want, got.Text)
		}
	}
	if len(p.did) != 1 || p.did[0] != "work a click 1" {
		t.Error(p.did)
	}
	p.agent = AgentPage{Err: "[1] is disabled."}
	if got := s.agentStep(p, proto.PageAsk{PageStep: proto.PageStep{Action: "read"}}); got.Error != "[1] is disabled." || got.Text != "" {
		t.Errorf("%+v", got)
	}
	for _, bad := range []proto.PageStep{{}, {Action: "eval"}, {Action: "click"}, {Action: "press"}, {Action: "open"}, {Action: "read", Width: 100}} {
		if got := s.agentStep(p, proto.PageAsk{PageStep: bad}); got.Error == "" {
			t.Errorf("%+v was done", bad)
		}
	}
	if got := s.agentStep(nil, proto.PageAsk{PageStep: proto.PageStep{Action: "read"}}); got.Error == "" {
		t.Error("done without a browser")
	}
}
