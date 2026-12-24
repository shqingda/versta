package view

import (
	"fmt"
	"reflect"
	"strings"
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

type fakePane struct {
	did   []string
	agent AgentPage // what an agent's page is after any step
}

func (p *fakePane) say(a ...any)                                { p.did = append(p.did, strings.TrimSpace(fmt.Sprintln(a...))) }
func (p *fakePane) Show(tab int, a string)                      { p.say("show", tab, a) }
func (p *fakePane) Load(tab int, a string)                      { p.say("load", tab, a) }
func (p *fakePane) Close(tab int)                               { p.say("close", tab) }
func (p *fakePane) Step(how string)                             { p.say(how) }
func (p *fakePane) Place(_, _, w, _ float64)                    { p.say("place", w) }
func (p *fakePane) Mark(tab int, on bool)                       { p.say("mark", tab, on) }
func (p *fakePane) Shoot(tab int, w float64, done func([]byte)) { p.say("shoot", tab, w) }
func (p *fakePane) Work(session string, job AgentJob, done func(AgentPage)) {
	p.say("work", session, job.Action, job.Ref)
	done(p.agent)
}

func TestWebPane(t *testing.T) {
	s := NewStore(t.TempDir(), nil, nil)
	p := &fakePane{}
	s.UseWebPane(p)
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{BrowserTabs: []string{"https://a.test/", "https://b.test/"}}
	browse := func(op string, i int, address string) {
		t.Helper()
		if _, err := s.browse(op, i, address); err != nil {
			t.Fatal(err)
		}
	}
	told := func(st WebState) *BrowserPane {
		t.Helper()
		if _, err := s.webChanged(st); err != nil {
			t.Fatal(err)
		}
		return s.browserPane()
	}
	s.showWeb()
	s.showWeb() // shown already
	// A link leads on: the tab follows without loading again.
	if v := told(WebState{Tab: 1, Asked: "https://a.test/", URL: "https://a.test/next", Title: "Next", Back: true}); !v.Native || !v.Back || v.URL != "https://a.test/next" || v.Tabs[0].Title != "Next" || v.Tabs[0].Site != "a.test" {
		t.Fatalf("%+v", v)
	}
	// One that does not come leaves the tab its address.
	if v := told(WebState{Tab: 1, Asked: "https://a.test/", URL: "https://a.test/", Err: "no"}); v.Err != "no" || v.URL != "https://a.test/next" {
		t.Fatalf("%+v", v)
	}
	// The tabs keep their pages: only one not seen before loads, and what
	// the one behind says is its own.
	browse("select", 1, "")
	if v := told(WebState{Tab: 1, Asked: "https://a.test/", URL: "https://a.test/late", Back: true}); v.URL != "https://b.test/" || v.Back || v.Tabs[0].URL != "https://a.test/late" {
		t.Fatalf("%+v", v)
	}
	browse("select", 0, "")
	browse("new", 0, "")
	browse("go", 0, "c.test")
	browse("close", 0, "")
	// What a page before the last one asked for says is late.
	if v := told(WebState{Tab: 3, Asked: "https://old.test/", URL: "https://old.test/"}); v.URL != "http://c.test" {
		t.Fatalf("%+v", v)
	}
	if want := []string{"show 1 https://a.test/", "show 2 https://b.test/", "show 1", "show 3", "load 3 http://c.test", "close 1"}; !reflect.DeepEqual(p.did, want) {
		t.Errorf("%q, want %q", p.did, want)
	}
	if _, err := s.shortcut("close"); err != nil || len(s.c.Settings.BrowserTabs) != 2 {
		t.Error("⌘W outside the browser closed one of its tabs")
	}
}
