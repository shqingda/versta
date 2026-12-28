package view

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestRemovedProjectComesBack(t *testing.T) {
	s := composing(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.c.Sessions = []proto.Session{
		{ID: "idle", Cwd: "/work/shop", Updated: now},
		{ID: "busy", Cwd: "/work/shop", Updated: now},
		{ID: "above", Cwd: "/work", Updated: now.Add(-time.Hour)},
	}
	s.c.Marks = map[string]string{"busy": "run"}
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	v := &Versta{s: s}
	shown := func() (ids []string) {
		s.call(func() {
			for _, r := range s.sessionRows() {
				ids = append(ids, r.ID)
			}
		})
		slices.Sort(ids)
		return ids
	}
	app := func() (a AppView) { s.call(func() { a = s.appView() }); return a }
	remove := func() {
		t.Helper()
		if err := v.RemoveProject("/work/shop"); err != nil {
			t.Fatal(err)
		}
		if got := shown(); !slices.Equal(got, []string{"above", "busy"}) || len(s.c.Sessions) != 3 {
			t.Fatalf("removed: %v of %d", got, len(s.c.Sessions))
		}
	}
	back := func(how string) {
		t.Helper()
		if got := shown(); len(got) != 3 || app().UndoProject != "" {
			t.Fatalf("%s: %v %q", how, got, app().UndoProject)
		}
	}

	remove()
	if a := app(); a.UndoProject != "/work/shop" || !strings.Contains(a.UndoLabel, "shop") {
		t.Fatalf("undo: %+v", a)
	}
	if err := v.RestoreProject("/work/shop"); err != nil {
		t.Fatal(err)
	}
	back("undo")

	remove()
	var dir string
	s.call(func() { dir = s.recentProject() })
	if dir != "/work" {
		t.Fatalf("a new session went to %q", dir)
	}
	if err := v.FilterProject("/work/shop"); err != nil {
		t.Fatal(err)
	}
	if err := v.FilterProject(""); err != nil {
		t.Fatal(err)
	}
	back("filter")

	remove()
	if err := v.NewSession("/work/shop"); err != nil {
		t.Fatal(err)
	}
	back("new session")
}

func TestDraftSidebarLifecycle(t *testing.T) {
	s := composing(t)
	now := time.Now()
	draft := proto.Session{ID: "draft", Cwd: "/recent", Empty: true}
	s.c.Current = &draft
	s.c.Sessions = []proto.Session{
		draft,
		{ID: "general", Cwd: noProjectPath(), Updated: now},
		{ID: "older", Cwd: "/old", Updated: now.Add(-2 * time.Hour)},
		{ID: "project", Cwd: "/recent", Updated: now.Add(-time.Hour)},
	}
	if dir := s.recentProject(); dir != "/recent" {
		t.Fatalf("default project: %s", dir)
	}
	if cmds, err := s.newChat("", nil); err != nil || len(cmds) != 0 {
		t.Fatalf("repeat new chat: %v %v", cmds, err)
	}
	if rows := s.sessionRows(); len(rows) != 3 || rows[0].Project != "" {
		t.Fatalf("before send: %+v", rows)
	}
	ids := s.visibleSessions()
	if ids[len(ids)-1] != "general" {
		t.Fatalf("conversation order: %v", ids)
	}
	s.c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventTurnStart, SessionID: draft.ID, At: now}})
	if rows := s.sessionRows(); len(rows) != 4 || rows[0].ID != "draft" || rows[0].Project != "recent" {
		t.Fatalf("after send: %+v", rows)
	}
}

// The overview shows what the session changed, with the inspector shut.
func TestOverviewReadsSessionChanges(t *testing.T) {
	s := composing(t)
	s.page = PageSession
	reads := func() bool {
		s.c.Changes.Stale, s.c.Changes.Loading = true, false
		return slices.ContainsFunc(s.follow(), func(c proto.Command) bool { return c.Method == proto.MethodChangesList })
	}
	if reads() {
		t.Fatal("read with nothing to show them")
	}
	s.c.Settings.Overview = true
	if !reads() {
		t.Fatal("not read for the overview")
	}
}

func TestSidebarShortTime(t *testing.T) {
	s := composing(t)
	now := time.Now()
	for elapsed, want := range map[time.Duration]string{2 * time.Minute: "2m", 59 * time.Minute: "59m", time.Hour: "1h", 24 * time.Hour: "1d", 72 * time.Hour: "3d"} {
		if got := s.rowAgo(now, proto.Session{ID: "older", Updated: now.Add(-elapsed)}); got != want {
			t.Errorf("%v: got %q, want %q", elapsed, got, want)
		}
	}
}

func TestProjectSwitchKeepsCenteredComposer(t *testing.T) {
	s := composing(t)
	s.page = PageSession
	s.flush()
	before := s.view
	if before.Current == nil || before.Current.Start == nil {
		t.Fatal("expected start page")
	}
	target := t.TempDir()
	if _, err := s.moveFresh(target); err != nil {
		t.Fatal(err)
	}
	s.flush()
	if s.view.Rev != before.Rev || s.view.Current == nil {
		t.Fatal("published blank intermediate session")
	}
	s.c.Current = &proto.Session{ID: "new", Cwd: target}
	s.flush()
	if s.view.Rev != before.Rev {
		t.Fatal("published incomplete session")
	}
	s.c.Phase = client.Ready
	s.flush()
	if s.view.Current == nil || s.view.Current.ID != "new" || s.view.Current.Start == nil || s.movingFresh {
		t.Fatal("new project not displayed")
	}
}

func TestOmitFolderOnlyAffectsNewChat(t *testing.T) {
	v, dir := s3Service(t)
	c := v.s.c
	c.Sessions = []proto.Session{{ID: "history", Cwd: dir}}
	if err := v.OmitFolder(dir); err != nil {
		t.Fatal(err)
	}
	if c.Cwd != noProjectPath() || !v.s.projectRows()[0].Omitted || v.s.recentProject() != noProjectSentinel {
		t.Fatal("removed folder still selected")
	}
	if rows := v.s.sessionRows(); len(rows) != 1 || rows[0].ID != "history" {
		t.Fatal("history hidden")
	}
	c.Phase = client.Ready
	if err := v.MoveNewSession(dir); err != nil {
		t.Fatal(err)
	}
	if v.s.projectRows()[0].Omitted || v.s.recentProject() != dir {
		t.Fatal("folder not restored")
	}
}

// The scheduled tasks page is the one row lit, not the session behind it too.
func TestNoSessionSelectedOnAutomations(t *testing.T) {
	s := scene(t)
	s.turns(1, false)
	selected := func() (n int) {
		for _, r := range s.sessionRows() {
			if r.Selected {
				n++
			}
		}
		return n
	}
	if n := selected(); n != 1 {
		t.Fatalf("%d sessions selected", n)
	}
	s.page = PageAutomations
	if n := selected(); n != 0 {
		t.Fatalf("%d sessions selected beside the tasks", n)
	}
}
