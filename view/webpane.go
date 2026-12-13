package view

import (
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/shqingda/versta/proto"
)

// WebPane is the native page the inspector's browser shows, which the app
// lays over the window where the page leaves room for it. Without one, as
// in a web preview, the page shows sites in a frame, which many refuse.
// Its methods return at once and take effect in order.
type WebPane interface {
	// Load opens an address, or empties the pane with ""; fresh leaves the
	// pages before behind, as for another tab.
	Load(address string, fresh bool)
	// Step goes "back" or "forward", does "reload" or "stop".
	Step(how string)
	// Place puts the pane somewhere in the window, in fractions of its size
	// from its top left; no width hides it.
	Place(x, y, w, h float64)
}

// WebState is what a WebPane shows.
type WebState struct {
	// Asked is the address last given to Load, by which what an earlier
	// page still reports is told apart.
	Asked         string
	URL, Title    string
	Back, Forward bool
	Loading       bool
	Err           string
}

type webPane struct {
	pane   WebPane
	asked  string // the last Load
	url    string // where the pane is, which its links change
	state  WebState
	titles map[string]string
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
// fractions of the window; no width hides it.
func (v *Versta) PlaceBrowser(x, y, w, h float64) {
	v.s.call(func() {
		s := v.s
		if s.web.pane == nil {
			return
		}
		if w > 0 {
			s.loadWeb(s.browserPane().URL, false)
		}
		s.web.pane.Place(x, y, w, h)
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

// loadWeb has the pane show address, again only when asked to.
func (s *Store) loadWeb(address string, again bool) {
	if address == "about:blank" {
		address = ""
	}
	w := &s.web
	if w.pane == nil || address == w.url && !again {
		return
	}
	w.asked, w.url = address, address
	w.state = WebState{Asked: address, URL: address, Loading: address != ""}
	w.pane.Load(address, !again)
}

// webChanged keeps what the pane says, and the address its links led to as
// the tab's.
func (s *Store) webChanged(st WebState) ([]proto.Command, error) {
	w := &s.web
	if st.Asked != w.asked || w.asked == "" {
		return nil, nil
	}
	w.state = st
	u, err := url.Parse(st.URL)
	if st.Loading || st.Err != "" || err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return nil, nil
	}
	if st.Title != "" {
		if w.titles == nil {
			w.titles = map[string]string{}
		}
		w.titles[st.URL] = st.Title
	}
	if st.URL == w.url || s.c.Settings == nil {
		return nil, nil
	}
	w.url = st.URL
	set := *s.c.Settings
	set.Quiet, set.Rules = slices.Clone(set.Quiet), slices.Clone(set.Rules)
	set.BrowserTabs = slices.Clone(set.BrowserTabs)
	i := min(max(set.BrowserTab, 0), len(set.BrowserTabs)-1)
	if i < 0 || set.BrowserTabs[i] == st.URL {
		return nil, nil
	}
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
