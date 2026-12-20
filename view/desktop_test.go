package view

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// What finished while the app gave way to its menu bar item is still told,
// and nothing else is.
func TestWatchTellsWhatRan(t *testing.T) {
	d := &s3Desktop{}
	s := NewStore("", nil, func(Patch) {})
	s.host = d
	s.Watch([]string{"done", "still"})
	s.c.Phase = client.Ready
	s.c.Sessions = []proto.Session{{ID: "done"}, {ID: "still"}, {ID: "old"}}
	s.c.Marks = map[string]string{"done": "unread", "still": "run", "old": "unread"}
	s.watch()
	if len(d.ids) != 0 {
		t.Fatal("told before the settings were read", d.ids)
	}
	s.c.Settings = &proto.Settings{}
	s.watch()
	s.c.Marks["still"] = "wait"
	s.watch()
	s.watch()
	if !slices.Equal(d.ids, []string{"done", "still"}) {
		t.Fatal(d.ids)
	}
	// The window to come shows it unread.
	cmds := <-s.out
	if len(s.out) != 0 || len(cmds) != 1 || cmds[0].Method != proto.MethodSessionFlag || string(cmds[0].Params) != `{"sessionId":"done","mark":"unread"}` {
		t.Fatal(cmds, len(s.out))
	}
}

// Following the sessions opens none: that would mark one read.
func TestWatchingOpensNothing(t *testing.T) {
	for _, watching := range []bool{true, false} {
		c := client.New("")
		c.Watching = watching
		cmds := c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version})
		opened := false
		for i := 0; i < len(cmds); i++ {
			var result any = map[string]any{}
			switch cmds[i].Method {
			case proto.MethodSessionList:
				result = []proto.Session{{ID: "one", Mark: "unread"}}
			case proto.MethodSessionGet:
				opened = true
				continue
			}
			raw, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			cmds = append(cmds, c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmds[i].ID, Result: raw})...)
		}
		if opened == watching {
			t.Fatalf("watching %v: opened %v", watching, opened)
		}
		if watching && (c.Phase != client.Ready || c.Marks["one"] != "unread") {
			t.Fatal(c.Phase, c.Marks)
		}
	}
}

// A notification can start the app, before there is a kernel to ask.
func TestNoticeWaitsForKernel(t *testing.T) {
	s := NewStore("", nil, func(Patch) {})
	s.notice = "x"
	if cmds := s.followNotice(); cmds != nil || s.notice != "x" {
		t.Fatal(cmds, s.notice)
	}
	s.c.Phase = client.Ready
	if cmds := s.followNotice(); len(cmds) != 1 || cmds[0].Method != proto.MethodSessionGet || s.notice != "" {
		t.Fatal(cmds, s.notice)
	}
}

// A kernel that crashed finished nothing: its turns failed.
func TestWatchAfterCrash(t *testing.T) {
	d := &noteDesktop{}
	s := NewStore("", nil, func(Patch) {})
	s.host = d
	s.c.Phase, s.c.Instance, s.c.Settings = client.Ready, "one", &proto.Settings{}
	s.c.Sessions = []proto.Session{{ID: "ran"}, {ID: "asked"}, {ID: "idle"}}
	s.c.Marks = map[string]string{"ran": "run", "asked": "wait"}
	s.watch()
	s.c.Instance = "two"
	clear(s.c.Marks)
	s.watch()
	s.watch()
	fail := locales.NotifyFail()
	if !slices.Equal(d.notes, []string{"ran " + fail, "asked " + fail}) || s.c.Marks["ran"] != "fail" {
		t.Fatal(d.notes, s.c.Marks)
	}
	d.notes = nil
	s.c.Instance = "three"
	s.watch()
	s.watch()
	if !slices.Equal(d.notes, []string{" " + locales.BackgroundRestarted()}) {
		t.Fatal(d.notes)
	}
}

type noteDesktop struct {
	s3Desktop
	notes []string
}

func (d *noteDesktop) Notify(id, _, body string) { d.notes = append(d.notes, id+" "+body) }
