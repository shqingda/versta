package view

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func tabStore(t *testing.T) (*Store, func(want string)) {
	t.Helper()
	s := NewStore(t.TempDir(), nil, nil)
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{}
	s.c.Current = &proto.Session{ID: "a", Cwd: "/a"}
	s.insp.open, s.insp.scope = true, ScopeSession
	return s, func(want string) {
		t.Helper()
		v, _ := s.inspectorView()
		var got []string
		for _, x := range v.Tabs {
			if x.ID == v.Front {
				x.ID = "[" + x.ID + "]"
			}
			got = append(got, x.ID)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("got %s, want %s", strings.Join(got, " "), want)
		}
	}
}

// Files and pages stand in one row, as they were opened; closing one shows
// what is beside it, whatever its kind.
func TestPanelTabs(t *testing.T) {
	s, row := tabStore(t)
	do := func(cmds []proto.Command, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	row("[changes]")
	do(s.runPalette("file:one.go"))
	do(s.shortcut("new-tab"))
	row("changes files:one.go [new:1]")
	do(s.browse("new", 0, "a.test"))
	row("changes files:one.go [browser:1]") // in the empty tab's place
	do(s.runPalette("file:two.go"))
	row("changes files:one.go browser:1 [files:two.go]")
	do(s.selectTab("files:one.go"))
	row("changes [files:one.go] browser:1 files:two.go")
	do(s.closeTab("files:two.go")) // one behind: the front stays
	row("changes [files:one.go] browser:1")
	do(s.shortcut("close"))
	row("changes [browser:1]")
	do(s.shortcut("close"))
	row("[changes]")
	if len(s.c.Settings.BrowserTabs) != 0 {
		t.Error("the page is kept")
	}
	// They come back the last one first.
	do(s.shortcut("undo-tab"))
	row("changes [browser:2]")
	do(s.shortcut("undo-tab"))
	row("changes browser:2 [files:one.go]")
	if _, err := s.selectTab("files:gone.go"); err == nil {
		t.Error("showed a tab that is not there")
	}
	do(s.selectTab(TabChanges))
	if do(s.shortcut("close")); s.insp.open {
		t.Error("⌘W on the changes leaves the panel open")
	}
}

// The folder's tree is a tab only while no file is picked from it.
func TestPanelFolderTab(t *testing.T) {
	s, row := tabStore(t)
	if _, err := s.showTab(TabFiles); err != nil {
		t.Fatal(err)
	}
	row("changes [files]")
	if err := s.pickFile("one.go"); err != nil {
		t.Fatal(err)
	}
	row("changes [files:one.go]")
	if _, err := s.showTab(TabBrowser); err != nil { // no page yet
		t.Fatal(err)
	}
	row("changes files:one.go [new:1]")
	if _, err := s.closeTab("new:1"); err != nil {
		t.Fatal(err)
	}
	row("changes [files:one.go]")
}

// Each folder has its own tabs, and is found as it was left.
func TestPanelTabsOfFolder(t *testing.T) {
	s, row := tabStore(t)
	a, b := s.c.Current, &proto.Session{ID: "b", Cwd: "/b"}
	s.c.Settings.BrowserTabs = []string{"https://old.test/"} // from before tabs had folders
	p := &fakePane{}
	s.UseWebPane(p)
	for _, address := range []string{"one.test", "two.test"} {
		if _, err := s.browse("new", 0, address); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.browse("select", 1, ""); err != nil {
		t.Fatal(err)
	}
	row("changes browser:1 [browser:2] browser:3")
	s.c.Current = b
	row("[changes]")
	if _, err := s.runPalette("file:b.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.browse("new", 0, "b.test"); err != nil {
		t.Fatal(err)
	}
	row("changes files:b.go [browser:4]")
	s.c.Current = a
	row("changes browser:1 [browser:2] browser:3")
	if got := p.did[len(p.did)-1]; got != "show 2" {
		t.Errorf("the page of the other folder stays: %q", got)
	}
	if _, err := s.browse("close", 0, ""); err != nil {
		t.Fatal(err)
	}
	row("changes [browser:2] browser:3")
	s.c.Current = b
	row("changes files:b.go [browser:4]")
	if want := []string{"/a", "/a", "/b"}; !slices.Equal(s.c.Settings.BrowserDirs, want) {
		t.Errorf("%q", s.c.Settings.BrowserDirs)
	}
}

func TestNewTabPane(t *testing.T) {
	s, _ := tabStore(t)
	s.c.Entries = []*client.Entry{
		{Role: client.Assistant, Output: "http://localhost:1/"},
		{Role: client.Tool, Output: "ready on http://localhost:4010/, see http://localhost:4010 or https://example.com"},
	}
	if p := s.newTabPane(); len(p.Running) != 0 {
		t.Errorf("nothing runs: %+v", p)
	}
	s.c.Jobs["a"] = []proto.Job{{ID: "j"}}
	s.c.Workspace.Files = []proto.ChangeFile{{Path: "/a/src/x.go"}, {Path: "/a/y.png", Binary: true}}
	set := s.c.Settings
	for _, u := range []string{"https://a.test/", "https://b.test/", "https://a.test/"} {
		seen(set, u, "")
	}
	p := s.newTabPane()
	if len(p.Running) != 1 || p.Running[0] != (PageRow{"http://localhost:4010", "localhost:4010"}) {
		t.Errorf("%+v", p.Running)
	}
	if !slices.Equal(p.Files, []string{"src/x.go"}) {
		t.Errorf("%+v", p.Files)
	}
	if len(p.Recent) != 2 || p.Recent[0].URL != "https://a.test/" || seen(set, "https://a.test/", "") {
		t.Errorf("%+v", p.Recent)
	}
}

// typedShell is a shell at its prompt that keeps what is typed.
type typedShell struct {
	fakeShell
	typed chan string
}

// running gives s a loop, as its methods called from the page need one.
func running(t *testing.T, s *Store) *Versta {
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	t.Cleanup(func() { close(s.jobs) })
	return &Versta{s: s}
}

func (f *typedShell) ReadSized(int64) (string, int64, bool, int, bool) {
	return "", 1, false, 80, false
}
func (f *typedShell) Write(text string) error { f.typed <- text; return nil }

// What is typed in an empty tab finds an address, files and pages seen, or
// runs in a terminal that takes the empty tab's place.
func TestNewTabInput(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"order.ts", "refund.ts"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := NewStore(dir, nil, func(Patch) {})
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{BrowserRecent: []proto.RecentPage{{URL: "http://localhost:4010/orders", Title: "Orders"}, {URL: "https://go.dev/"}}}
	s.c.Current = &proto.Session{ID: "a", Cwd: dir}
	s.insp.open, s.insp.scope = true, ScopeSession
	sh := &typedShell{typed: make(chan string, 1)}
	s.UseBackgroundShells(func(_, _, _ string) (Shell, error) { return sh, nil })
	s.InitTerminals(filepath.Join(dir, "tabs.json"))
	v := running(t, s)

	if m := v.FindTabs(" order "); m.Address != "" || len(m.Files) != 1 || m.Files[0] != "order.ts" || len(m.Pages) != 1 || m.Pages[0].Title != "Orders" {
		t.Errorf("order: %+v", m)
	}
	if m := v.FindTabs("localhost:3000"); m.Address != "http://localhost:3000" {
		t.Errorf("address: %+v", m)
	}
	if m := v.FindTabs(" "); m.Files == nil || m.Pages == nil || len(m.Files)+len(m.Pages) > 0 {
		t.Errorf("nothing typed: %+v", m)
	}

	s.front(TabNew)
	if err := v.RunInTerminal(" "); err == nil {
		t.Error("ran nothing")
	}
	if err := v.RunInTerminal("npm test"); err != nil {
		t.Fatal(err)
	}
	if view, _ := s.inspectorView(); view.Tab != TabTerminal || len(view.Tabs) != 2 {
		t.Errorf("tabs after a command: %+v", view.Tabs)
	}
	select {
	case got := <-sh.typed:
		if got != "npm test\r" {
			t.Errorf("typed %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("the command was not typed")
	}
}

// A file's changes show in the tab of changes, whatever it compares.
func TestShowFileDiff(t *testing.T) {
	s, row := tabStore(t)
	s.emit = func(Patch) {}
	v := running(t, s)
	s.insp.tab = TabFiles
	if err := v.ShowFileDiff("src/one.go"); err != nil {
		t.Fatal(err)
	}
	row("[changes]")
	if s.insp.jumpPath != "/a/src/one.go" || s.insp.jumpSession != "a" || s.insp.jumpRev != 1 {
		t.Errorf("jump %q in %q, %d", s.insp.jumpPath, s.insp.jumpSession, s.insp.jumpRev)
	}
	if v.ShowFileDiff("") == nil {
		t.Error("no file was taken")
	}
}

// Each press of the button opens one more empty tab.
func TestNewTabs(t *testing.T) {
	s, row := tabStore(t)
	for range 2 {
		if _, err := s.showTab(TabNew); err != nil {
			t.Fatal(err)
		}
		s.panelTabs()
	}
	row("changes new:1 [new:2]")
	if _, err := s.selectTab("new:1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.browse("new", 0, "a.test"); err != nil {
		t.Fatal(err)
	}
	row("changes [browser:1] new:2")
	if _, err := s.selectTab("new:2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.closeTab("new:2"); err != nil {
		t.Fatal(err)
	}
	row("changes [browser:1]")
}

// From an empty tab the files are the folder's, beside a file already open.
func TestNewTabFiles(t *testing.T) {
	s, row := tabStore(t)
	s.emit = func(Patch) {}
	v := running(t, s)
	for _, err := range []error{v.PickFile("one.go"), v.ShowInspectorTab(TabNew)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	row("changes files:one.go [new:1]")
	if err := v.ShowInspectorTab(TabFiles); err != nil {
		t.Fatal(err)
	}
	row("changes files:one.go [files]")
}
