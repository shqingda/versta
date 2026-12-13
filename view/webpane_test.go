package view

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestWebAddress(t *testing.T) {
	const search = "https://www.google.com/search?q="
	for typed, want := range map[string]string{
		"example.com":           "https://example.com",
		"example.com/a?b=1":     "https://example.com/a?b=1",
		"localhost:5173/x":      "http://localhost:5173/x",
		"[::1]:80":              "http://[::1]:80",
		"app.test":              "http://app.test",
		"devbox:3000":           "http://devbox:3000",
		"192.168.1.2:8080":      "http://192.168.1.2:8080",
		"http://example.com":    "http://example.com",
		"中文.com":                "https://%E4%B8%AD%E6%96%87.com",
		"go generics":           search + "go+generics",
		"versta":                search + "versta",
		"怎么 用 go?":              search + "%E6%80%8E%E4%B9%88+%E7%94%A8+go%3F",
		"v1.25":                 search + "v1.25",
		"file:///etc/passwd":    search + "file%3A%2F%2F%2Fetc%2Fpasswd",
		"javascript:alert(1)":   search + "javascript%3Aalert%281%29",
		"what is example.com ?": search + "what+is+example.com+%3F",
	} {
		if got, err := webAddress(typed); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", typed, got, err, want)
		}
	}
	if _, err := webAddress("  "); err == nil {
		t.Error("nothing typed is no address")
	}
}

type fakePane struct{ did []string }

func (p *fakePane) Load(a string, fresh bool) {
	p.did = append(p.did, fmt.Sprint("load ", a, " ", fresh))
}
func (p *fakePane) Step(how string)          { p.did = append(p.did, how) }
func (p *fakePane) Place(_, _, w, _ float64) { p.did = append(p.did, fmt.Sprint("place ", w)) }

func TestWebPane(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	p := &fakePane{}
	s.UseWebPane(p)
	s.c.Phase = client.Ready
	set := proto.Settings{BrowserTabs: []string{"https://a.test/", "https://b.test/"}}
	s.c.Settings = &set
	s.loadWeb(s.browserPane().URL, false)
	s.loadWeb(s.browserPane().URL, false) // shown already
	// A link leads on: the tab follows without loading again.
	if _, err := s.webChanged(WebState{Asked: "https://a.test/", URL: "https://a.test/next", Title: "Next", Back: true}); err != nil {
		t.Fatal(err)
	}
	if v := s.browserPane(); !v.Native || !v.Back || s.web.url != "https://a.test/next" || s.web.titles["https://a.test/next"] != "Next" {
		t.Fatalf("%+v", v)
	}
	// One that does not come leaves the tab its address.
	if cmds, err := s.webChanged(WebState{Asked: "https://a.test/", URL: "https://a.test/", Err: "no"}); err != nil || cmds != nil || s.browserPane().Err != "no" {
		t.Fatal(cmds, err)
	}
	if _, err := s.browse("select", 1, ""); err != nil {
		t.Fatal(err)
	}
	// What the page before still says is not the new tab's.
	if _, err := s.webChanged(WebState{Asked: "https://a.test/", URL: "https://a.test/late"}); err != nil || s.web.url != "https://b.test/" {
		t.Fatal(s.web.url, err)
	}
	if want := []string{"load https://a.test/ true", "load https://b.test/ true"}; !reflect.DeepEqual(p.did, want) {
		t.Errorf("%q, want %q", p.did, want)
	}
}
