package view

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Desktop is what the app tells the system about its sessions: a Dock
// badge with how many wait on the user, a notification when one starts
// waiting or finishes while the app is in the background, keeping the
// machine awake while one runs, and the app's appearance. A Host may be a
// Desktop too.
type Desktop interface {
	Active() bool
	Badge(n int)
	// Notify shows a notification about the session id; clicking it opens
	// the session (the app calls Versta.OpenSession).
	Notify(id, title, body string)
	// NotifyAsk is Notify with buttons to allow or deny the approval, which
	// body tells in full (the app calls Store.AnswerNotice).
	NotifyAsk(id, title, body, approval string)
	SetAwake(on bool)
	// Appearance shows the app light, dark, or as the system is ("").
	Appearance(theme string)
}

// desk is what was last told to the Desktop.
type desk struct {
	marks map[string]string
	badge int
	awake bool
	theme string
	// instance is the kernel the marks are from.
	checks   string // the open pull request and its checks, as last seen
	instance string
}

// Watch has the store only follow the sessions for the Desktop, opening none.
// What became of those running, which ran when the app quit, is told even if
// it happened before the store connected. Call it before Serve.
func (s *Store) Watch(running []string) {
	s.c.Watching = true
	if len(running) == 0 {
		return
	}
	s.desk.marks = map[string]string{}
	for _, id := range running {
		s.desk.marks[id] = "run"
	}
}

// OpenNotice opens what the notification id is about, once the kernel is
// ready: a click on it can start the app.
func (s *Store) OpenNotice(id string) {
	s.call(func() {
		s.notice = id
		s.dirty = true
	})
}

// AnswerNotice allows or denies what a notification asked. One that finds no
// kernel yet, as it started the app, opens the session instead.
func (s *Store) AnswerNotice(id, approval string, allow bool) {
	s.call(func() {
		s.dirty = true
		if s.c.Phase != client.Ready {
			s.notice = id
			return
		}
		cmds, err := s.c.RespondIn(id, approval, allow)
		if err != nil {
			s.err = err.Error()
		}
		s.send(cmds)
	})
}

// notifyWait tells that a session waits, with buttons when the notification
// shows all there is to decide on.
func (s *Store) notifyWait(d Desktop, id, title string) {
	a := s.c.Asked[id]
	if text := noticeAsk(a); text != "" {
		d.NotifyAsk(id, title, text, a.ID)
		return
	}
	d.Notify(id, title, locales.NotifyWait())
}

// maxNoticeAsk is what a banner shows without cutting it, in runes.
const maxNoticeAsk = 120

// noticeAsk is an approval in a line, "" when it has to be read in the
// window: a question, a change to files, a long or odd command, one that
// leaves the sandbox.
func noticeAsk(a proto.Approval) string {
	var args struct {
		Unrestricted bool `json:"unrestricted"`
	}
	_ = json.Unmarshal(a.Args, &args)
	if a.ID == "" || args.Unrestricted || !slices.Contains([]string{"read", "exec"}, a.Kind) {
		return ""
	}
	text := a.Command
	if a.Kind != "exec" {
		paths := make([]string, len(a.Paths))
		for i, p := range a.Paths {
			paths[i] = tildePath(p)
		}
		if text = strings.Join(paths, ", "); text != "" {
			text = a.Tool + ": " + text
		}
	}
	odd := func(r rune) bool { return !unicode.IsPrint(r) }
	if utf8.RuneCountInString(text) > maxNoticeAsk || strings.ContainsFunc(text, odd) {
		return ""
	}
	return text
}

// followNotice opens what OpenNotice asked for.
func (s *Store) followNotice() []proto.Command {
	if s.notice == "" || s.c.Phase != client.Ready {
		return nil
	}
	id := s.notice
	s.notice = ""
	var cmds []proto.Command
	var err error
	if strings.HasPrefix(id, "auto:") {
		s.page = PageAutomations
		cmds, err = s.c.ReadAutomations()
	} else {
		s.page = PageSession
		cmds, err = s.c.Open(id)
	}
	if err != nil {
		s.err = err.Error()
	}
	return cmds
}

// watch compares the sessions' states with those last seen and tells the
// Desktop what changed. It runs on the loop, after frames from the kernel.
func (s *Store) watch() {
	d, ok := s.host.(Desktop)
	if !ok || s.c.Phase != client.Ready || s.c.Watching && s.c.Settings == nil {
		return
	}
	c := s.c
	set := proto.Settings{}
	if c.Settings != nil {
		set = *c.Settings
	}
	if set.Theme != s.desk.theme {
		s.desk.theme = set.Theme
		d.Appearance(set.Theme)
	}
	first := s.desk.marks == nil
	if first {
		s.desk.marks = map[string]string{}
	}
	quiet := func(kind string) bool { return slices.Contains(set.Quiet, kind) }
	active := !first && d.Active() && set.NotifyWhen != "always"
	waiting, running := 0, false
	// Another kernel than before: the last one ended without a word, and
	// what it ran was cut off.
	restarted := s.desk.instance != "" && s.desk.instance != c.Instance
	s.desk.instance = c.Instance
	cut := false
	for _, x := range c.Sessions {
		st := s.mark(x)
		switch st {
		case "wait":
			waiting++
		case "run":
			running = true
		}
		was, known := s.desk.marks[x.ID]
		if restarted && (was == "run" || was == "wait") && st != "run" && st != "wait" {
			st, cut = "fail", true
			if c.Current == nil || c.Current.ID != x.ID {
				c.Marks[x.ID] = st
			}
		}
		s.desk.marks[x.ID] = st
		if c.TaskSessions[x.ID] {
			if st != "run" && st != "wait" && was != "" {
				delete(c.TaskSessions, x.ID)
			}
			continue
		}
		if c.Watching && (was == "run" || was == "wait") && st != "run" && st != "wait" {
			mark := "unread"
			if st == "fail" {
				mark = st
			}
			s.send(c.KeepMark(x.ID, mark))
		}
		if first || !known || active || st == was || set.NotifyWhen == "never" {
			continue
		}
		switch {
		case st == "wait" && !quiet("wait"):
			s.notifyWait(d, x.ID, sessionTitle(x))
		case (was == "run" || restarted) && st == "fail" && !quiet("fail"):
			d.Notify(x.ID, sessionTitle(x), locales.NotifyFail())
		case was == "run" && (st == "unread" || st == "") && !quiet("done"):
			d.Notify(x.ID, sessionTitle(x), or(excerpt(c.Said[x.ID]), locales.NotifyDone()))
		}
	}
	if ended := s.checksEnded(c); ended != "" && !active && set.NotifyWhen != "never" && !quiet(map[string]string{"pass": "done", "fail": "fail"}[ended]) {
		d.Notify(c.Current.ID, sessionTitle(*c.Current), prLabel(c.Workspace.PR))
	}
	if restarted && !cut && !active && set.NotifyWhen != "never" {
		d.Notify("", "Versta", locales.BackgroundRestarted())
	}
	for _, it := range c.AutomationAlerts {
		if set.NotifyWhen == "never" || active || it.Notify == "off" {
			continue
		}
		var body string
		switch it.LastStatus {
		case "waiting":
			if !quiet("wait") && it.LastSessionID != "" {
				s.notifyWait(d, it.LastSessionID, it.Name)
			} else if !quiet("wait") {
				d.Notify("auto:"+it.ID, it.Name, locales.NotifyWait())
			}
			continue
		case "error":
			if quiet("fail") {
				continue
			}
			body = locales.AutomationFailed(it.LastError)
		case "ok":
			if quiet("done") || it.Notify == "attention" {
				continue
			}
			body = or(excerpt(c.Said[it.LastSessionID]), locales.AutomationDone())
		default:
			continue
		}
		// Use the session from this run, even if another run finishes before the click.
		id := it.LastSessionID
		if id == "" {
			id = "auto:" + it.ID
		}
		d.Notify(id, it.Name, body)
	}
	c.AutomationAlerts = nil
	if quiet("badge") {
		waiting = 0
	}
	if waiting != s.desk.badge {
		s.desk.badge = waiting
		d.Badge(waiting)
	}
	if awake := set.PreventSleep && running; awake != s.desk.awake {
		s.desk.awake = awake
		d.SetAwake(awake)
	}
}

// maxExcerpt is more than a notification shows, in runes.
const maxExcerpt = 200

var (
	mdLink  = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	mdStart = regexp.MustCompile(`^\s*(?:#{1,6}\s+|>\s*|[-*+]\s+(?:\[[ xX]\]\s+)?)`)
	mdRule  = regexp.MustCompile(`^[\s|:*_-]*$`)
)

// excerpt is the beginning of a reply in Markdown as plain text on one line,
// without its code blocks.
func excerpt(md string) string {
	var out []string
	fenced := false
	for line := range strings.Lines(md) {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			fenced = !fenced
			continue
		}
		if fenced || mdRule.MatchString(line) {
			continue
		}
		line = mdLink.ReplaceAllString(mdStart.ReplaceAllString(line, ""), "$1")
		line = strings.NewReplacer("**", "", "__", "", "`", "").Replace(line)
		out = append(out, strings.TrimSpace(line))
	}
	r := []rune(strings.Join(out, " "))
	if len(r) > maxExcerpt {
		return strings.TrimSpace(string(r[:maxExcerpt])) + "…"
	}
	return string(r)
}
