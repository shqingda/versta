package view

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestOpenPage(t *testing.T) {
	v, dir := s3Service(t)
	s := v.s
	p := &fakePane{}
	s.UseWebPane(p)
	defer s.ClosePages()
	page := filepath.Join(dir, "design", "a.html")
	if err := os.Mkdir(filepath.Dir(page), 0o755); err != nil {
		t.Fatal(err)
	}
	s3Write(t, page, "<title>One &amp; two</title><p>hi")
	s3Write(t, filepath.Join(dir, "note.txt"), "no page")
	id := s.c.Current.ID
	for _, bad := range []string{"note.txt", "../a.html", "/etc/a.html", "none.html"} {
		if v.OpenPage(id, bad) == nil {
			t.Errorf("%s opened", bad)
		}
	}
	if v.OpenPage("another", "design/a.html") == nil {
		t.Error("opened for another session")
	}
	for range 2 {
		if err := v.OpenPage(id, "design/a.html"); err != nil {
			t.Fatal(err)
		}
	}
	// The tab is kept by the file, not by where it is served now.
	if tabs := s.c.Settings.BrowserTabs; !reflect.DeepEqual(tabs, []string{pageURL(page)}) {
		t.Fatalf("%q", tabs)
	}
	if len(p.did) != 1 || !strings.HasPrefix(p.did[0], "show 1 http://127.0.0.1:") {
		t.Fatalf("%q", p.did)
	}
	asked := s.web.tabs[1].asked
	served, _, _ := strings.Cut(asked, "?")
	v.WebChanged(WebState{Tab: 1, Asked: asked, URL: served, Title: "One"})
	if b := s.browserPane(); b.URL != pageURL(page) || b.Tabs[0].Site != "a.html" || b.Tabs[0].Title != "One" {
		t.Fatalf("%+v", b)
	}
	// Typing it over again keeps it; another file cannot be typed.
	if err := v.Browse("go", 0, pageURL(page)); err != nil || s.c.Settings.BrowserTabs[0] != pageURL(page) {
		t.Fatal(err, s.c.Settings.BrowserTabs)
	}
	// After a restart the tab is there still, wherever it is served now.
	again := NewStore(dir, nil, nil)
	defer again.ClosePages()
	q := &fakePane{}
	again.UseWebPane(q)
	again.c.Phase, again.c.Current = client.Ready, s.c.Current
	again.c.Settings = &proto.Settings{BrowserTabs: []string{pageURL(page)}}
	again.insp.open, again.insp.tab = true, TabBrowser
	again.showWeb()
	if len(q.did) != 1 || !strings.HasPrefix(q.did[0], "show 1 http://127.0.0.1:") {
		t.Fatalf("restored: %q", q.did)
	}
	if got, err := v.PagePreview(id, page); err != nil || got == nil || got.Title != "One & two" || got.HTML == "" {
		t.Fatalf("%+v %v", got, err)
	}
	if err := os.Remove(page); err != nil {
		t.Fatal(err)
	}
	if got, err := v.PagePreview(id, "design/a.html"); err != nil || got != nil {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestMarkPage(t *testing.T) {
	v, dir := s3Service(t)
	s := v.s
	p := &fakePane{}
	s.UseWebPane(p)
	defer s.ClosePages()
	s3Write(t, filepath.Join(dir, "a.html"), "<p>hi")
	id := s.c.Current.ID
	if err := v.OpenPage(id, "a.html"); err != nil {
		t.Fatal(err)
	}
	type result struct {
		text string
		err  error
	}
	begin := func() chan result {
		t.Helper()
		done := make(chan result, 1)
		go func() {
			text, err := v.MarkPage(context.Background(), id)
			done <- result{text, err}
		}()
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
			var on bool
			s.call(func() { on = s.browserPane().Marking })
			if on {
				return done
			}
		}
		t.Fatal("never began")
		return nil
	}
	done := begin()
	if _, err := v.MarkPage(context.Background(), id); err == nil {
		t.Error("marked twice at once")
	}
	if err := v.StopMarking(); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.text != "" || r.err != nil {
		t.Errorf("given up: %+v", r)
	}
	// A page that goes away takes its marks with it.
	done = begin()
	s.call(func() {
		_, _ = s.webChanged(WebState{Tab: 1, Asked: s.web.tabs[1].asked, URL: "http://a.test", Loading: true})
	})
	if r := <-done; r.text != "" || r.err != nil {
		t.Errorf("left: %+v", r)
	}
	// Marks for a session no longer open go nowhere.
	done = begin()
	s.call(func() { s.c.Current = &proto.Session{ID: "other", Cwd: dir} })
	v.PageMarked(1, `[{"kind":"box"}]`, []byte("\x89PNG\r\n\x1a\n"))
	if r := <-done; r.err == nil {
		t.Errorf("another session: %+v", r)
	}
	s.call(func() {
		if len(s.c.DraftImages) != 0 {
			t.Error("the picture went to another session")
		}
	})
}

func TestMarkText(t *testing.T) {
	got := markText("a.html", `[{"kind":"pick","selector":"button.buy","text":"Buy\n now","w":120,"h":40},{"kind":"text","note":"too\ntight","selector":"p"},{"kind":"pen"}]`, true)
	lines := strings.Split(got, "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], "a.html") || lines[1] != `1. button.buy "Buy now" 120×40` || lines[2] != "2. too tight — p" {
		t.Errorf("%q", lines)
	}
}

func TestPreviewCards(t *testing.T) {
	v, dir := s3Service(t)
	s := v.s
	c := s.c
	call := func(turn int, name, path string, failed bool) *client.Entry {
		return &client.Entry{Role: client.Tool, Text: name, Done: true, Failed: failed, Turn: turn, CallID: path, Args: []byte(`{"path":"` + path + `"}`)}
	}
	c.Turns = []client.Turn{{Seq: 1, Done: true}, {Seq: 5, Done: true}}
	c.Entries = []*client.Entry{
		{Key: 1, Role: client.User, Text: "a", Turn: 0},
		call(0, "write_file", "a.html", false), call(0, "write_file", filepath.Join(dir, "b.html"), false),
		{Key: 4, Role: client.Assistant, Text: "done", Turn: 0},
		{Key: 5, Role: client.User, Text: "b", Turn: 1},
		call(1, "edit_file", "a.html", false), call(1, "read_file", "c.html", false), call(1, "write_file", "d.html", true),
		call(1, "write_file", "/etc/e.html", false), call(1, "write_file", "f.go", false),
		{Key: 9, Role: client.Assistant, Text: "done", Turn: 1},
	}
	cards := func() (out []string) {
		for _, it := range s.items() {
			if it.Kind == ItemPreview {
				out = append(out, it.ID)
			}
		}
		return out
	}
	if got, want := cards(), []string{"page:1:b.html", "page:5:a.html"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	c.Changes.Reverted = map[int64]bool{5: true}
	if got, want := cards(), []string{"page:1:a.html", "page:1:b.html"}; !slices.Equal(got, want) {
		t.Errorf("after undoing: %q, want %q", got, want)
	}
}

func TestFoldInspector(t *testing.T) {
	v, _ := s3Service(t)
	s := v.s
	folded := func() (is bool) {
		s.call(func() { is = s.insp.maximized && s.insp.folded })
		return
	}
	s.call(func() { s.insp.open = true })
	for _, step := range []struct {
		do   func() error
		want bool
	}{
		{func() error { return v.FoldInspector(true) }, false},
		{func() error { return v.MaximizeInspector(true) }, true},
		{func() error { return v.MaximizeInspector(false) }, false},
		{func() error { return v.MaximizeInspector(true) }, true},
		{func() error { return v.FoldInspector(false) }, false},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		if folded() != step.want {
			t.Fatalf("folded = %v", !step.want)
		}
	}
}
