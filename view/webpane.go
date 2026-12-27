package view

import (
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/shqingda/versta/host/pages"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// WebPane is the native page the inspector's browser shows, which the app
// lays over the window where the page leaves room for it. Without one, as
// in a web preview, the page shows sites in a frame, which many refuse.
// Its methods return at once and take effect in order.
type WebPane interface {
	// Show brings tab in front, each with a page of its own that stays as
	// it is behind the others. address is what a tab not seen before opens,
	// with nothing for one that is still empty.
	Show(tab int, address string)
	// Load opens an address in tab.
	Load(tab int, address string)
	// Close lets go of tab's page.
	Close(tab int)
	// Step goes "back" or "forward" in the tab in front, does "reload" or
	// "stop".
	Step(how string)
	// Place puts the pane somewhere in the window, in fractions of its size
	// from its top left; no width hides it. holes are the parts of it that
	// are left to the window's page, five numbers each: x, y, w, h and the
	// radius of its corners, which is of the window's width.
	Place(x, y, w, h float64, holes []float64)
	// Mark has the user mark tab's page, or ends that; the app tells
	// PageMarked when they are done.
	Mark(tab int, on bool)
	// Shoot calls done with a JPEG of the first screen of tab's page in a
	// desktop window, width points wide, or with nothing.
	Shoot(tab int, width float64, done func([]byte))
	// Work takes a step in the page of a session's agent, which the user does
	// not see, and calls done with how it is then.
	Work(session string, job AgentJob, done func(AgentPage))
}

// WebState is what a tab of a WebPane shows.
type WebState struct {
	Tab int
	// Asked is the address last loaded in the tab, by which what an earlier
	// page still reports is told apart.
	Asked         string
	URL, Title    string
	Back, Forward bool
	Loading       bool
	Err           string
}

type webPane struct {
	pane   WebPane
	ids    []int // of the settings' BrowserTabs, as the pane knows them
	last   int   // the last ID given
	front  int
	at     map[string]int  // the tab in front in each folder, by ID
	tabs   map[int]*webTab // the ones whose page the pane has
	titles map[string]string
	local  localPages
	agents pages.Server // serves the agents' pages, apart from the user's
}

type webTab struct {
	asked string // the last address loaded
	url   string // where its links led since
	state WebState
}

// UseWebPane gives the browser its native page. Call it before Serve.
func (s *Store) UseWebPane(p WebPane) { s.web.pane = p }

// WebChanged tells what the WebPane shows now.
func (v *Versta) WebChanged(st WebState) {
	v.s.call(func() {
		cmds, err := v.s.webChanged(st)
		v.s.dirty = true
		if err == nil { // the tab keeps its former address while there is no kernel
			v.s.send(cmds)
		}
	})
}

// PlaceBrowser says where the page leaves room for the browser's, in
// fractions of the window; no width hides it. holes are what of the page shows
// through the browser's, as WebPane.Place has it.
func (v *Versta) PlaceBrowser(x, y, w, h float64, holes []float64) {
	v.s.call(func() {
		s := v.s
		if s.web.pane == nil || len(holes)%5 != 0 {
			return
		}
		if w > 0 {
			s.showWeb()
		}
		s.web.pane.Place(x, y, w, h, holes)
		s.watchPage(w > 0)
	})
}

// StepBrowser goes "back" or "forward" in the tab in front, does "reload"
// or "stop".
func (v *Versta) StepBrowser(how string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.web.pane == nil || !slices.Contains([]string{"back", "forward", "reload", "stop"}, how) {
			return nil, errNoRequest
		}
		v.s.web.pane.Step(how)
		return nil, nil
	})
}

// sync gives each of n tabs an ID.
func (w *webPane) sync(n int) {
	for len(w.ids) < n {
		w.last++
		w.ids = append(w.ids, w.last)
	}
	for _, id := range w.ids[n:] {
		w.close(id)
	}
	w.ids = w.ids[:n]
}

func (w *webPane) close(id int) {
	if w.tabs[id] != nil {
		if m := w.local.mark; m != nil && m.tab == id {
			w.local.mark = nil
			m.done <- pageMarks{}
		}
		delete(w.tabs, id)
		w.pane.Close(id)
	}
}

// load has tab id open an address, and returns the one to ask the pane for:
// a file of the user's is served from this machine.
func (w *webPane) load(id int, address string) string {
	if w.tabs == nil {
		w.tabs = map[int]*webTab{}
	}
	t := &webTab{asked: address, url: address, state: WebState{URL: address, Loading: true}}
	if file, ok := pageFile(address); ok {
		served, err := w.local.server.Address(file)
		if err != nil {
			served, t.state = blankPage, WebState{URL: address, Err: locales.FileUnreadable()}
		}
		t.asked = served
	}
	w.tabs[id] = t
	return t.asked
}

// showWeb has the pane show the tab in front, as it was left.
func (s *Store) showWeb() {
	w := &s.web
	if w.pane == nil || s.c.Settings == nil {
		return
	}
	tabs := s.c.Settings.BrowserTabs
	id, address := 0, ""
	if pages, front := s.pages(); front >= 0 {
		i := pages[front]
		id = w.ids[i]
		if w.tabs[id] == nil && tabs[i] != blankPage {
			address = w.load(id, tabs[i])
		}
	}
	if id != w.front || address != "" {
		w.front = id
		w.pane.Show(id, address)
	}
}

// webChanged keeps what the pane says, and the address its links led to as
// the tab's.
func (s *Store) webChanged(st WebState) ([]proto.Command, error) {
	w := &s.web
	t, i := w.tabs[st.Tab], slices.Index(w.ids, st.Tab)
	if t == nil || i < 0 || st.Asked != t.asked || t.asked == blankPage {
		return nil, nil
	}
	file, local := w.local.server.File(st.URL)
	if local {
		st.URL = pageURL(file)
	}
	loaded := t.state.Loading && !st.Loading && st.Err == ""
	t.state = st
	if m := w.local.mark; m != nil && m.tab == st.Tab && st.Loading {
		s.endMark(m) // the marks went with the page
	}
	if local && loaded {
		s.pageLoaded(st.Tab, file)
	}
	u, err := url.Parse(st.URL)
	if st.Loading || st.Err != "" || err != nil || u.Scheme != "http" && u.Scheme != "https" && !local {
		return nil, nil
	}
	if st.Title != "" {
		if w.titles == nil {
			w.titles = map[string]string{}
		}
		w.titles[st.URL] = st.Title
	}
	if s.c.Settings == nil || i >= len(s.c.Settings.BrowserTabs) {
		return nil, nil
	}
	set := *s.c.Settings
	if !seen(&set, st.URL, st.Title) && st.URL == t.url {
		return nil, nil
	}
	t.url = st.URL
	set.Quiet, set.Rules = slices.Clone(set.Quiet), slices.Clone(set.Rules)
	set.BrowserTabs = slices.Clone(set.BrowserTabs)
	set.BrowserTabs[i] = st.URL
	return s.c.SaveSettings(set)
}

// webAddress is what the user typed in the address field: an address with
// its scheme added, http for this machine and https for the rest, or a
// search for what is not one.
func webAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errNoRequest
	}
	typed := s
	if !strings.Contains(s, "://") {
		host, _, _ := strings.Cut(s, "/")
		host, _, _ = strings.Cut(host, "?")
		host, _, _ = strings.Cut(host, "#")
		name, port := host, ""
		if h, p, err := net.SplitHostPort(host); err == nil {
			name, port = h, p
		}
		name = strings.Trim(name, "[]")
		local := name == "localhost" || name == "127.0.0.1" || name == "::1" || strings.HasSuffix(name, ".localhost") || strings.HasSuffix(name, ".test")
		digits := port != "" && strings.Trim(port, "0123456789") == ""
		switch {
		case strings.ContainsAny(s, " \t\n") || !local && !digits && net.ParseIP(name) == nil && !dotted(name):
			return searchURL(typed), nil
		case local || digits && !dotted(name):
			s = "http://" + s
		default:
			s = "https://" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return searchURL(typed), nil
	}
	return u.String(), nil
}

// dotted reports whether name looks like a site's: parts between dots, the
// last not a number, as in a version or a price.
func dotted(name string) bool {
	i := strings.LastIndexByte(name, '.')
	return i > 0 && i < len(name)-1 && !strings.Contains(name, "..") && strings.Trim(name[i+1:], "0123456789") != ""
}

func searchURL(q string) string { return "https://www.google.com/search?q=" + url.QueryEscape(q) }
