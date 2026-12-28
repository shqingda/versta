package view

import (
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 右侧面板的一行标签：变更固定在最前，后面是打开的文件、终端和网页。
// 文件和网页跟着项目文件夹走，同一文件夹的会话看到同一组；终端只属于打开它的会话。

// PanelTab is a tab of the panel. ID names it among all of them, Kind is
// what it shows, one of the Tab constants.
type PanelTab struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	Tip  string `json:"tip,omitempty"`
	Icon string `json:"icon,omitempty"` // of a file, as in the tree
}

// NewTabPane is what an empty tab offers to open.
type NewTabPane struct {
	// Running are the pages the session's background commands serve.
	Running []PageRow `json:"running"`
	// Files are the ones changed, not yet committed.
	Files []string `json:"files"`
	// Recent are the pages seen last.
	Recent []PageRow `json:"recent"`
}

// PageRow is a page to open.
type PageRow struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// folder is the open session's, "" without one.
func (s *Store) folder() string {
	if s.c.Current == nil {
		return ""
	}
	return s.c.Current.Cwd
}

// panelRoot has the panel show what it last did in the session.
func (s *Store) panelRoot() {
	i, id := &s.insp, s.currentID()
	if i.root == id {
		return
	}
	if i.root != "" {
		if i.fronts == nil {
			i.fronts = map[string]string{}
		}
		i.fronts[i.root] = i.tab
		i.tab, i.fresh = i.fronts[id], nil
	}
	i.root = id
}

// front puts a kind of tab in front, for TabNew one more. An empty tab was there to open
// something in, so it goes as that comes.
func (s *Store) front(tab string) {
	s.panelRoot()
	i := &s.insp
	if tab == TabNew {
		i.blanks++
		i.blank = i.blanks
		i.fresh = append(i.fresh, i.blank)
	} else if i.tab == TabNew {
		i.fresh = slices.DeleteFunc(i.fresh, func(n int) bool { return n == i.blank })
	}
	i.tab = tab
}

// panelTabs are the tabs in the order they were opened, and which is in
// front.
func (s *Store) panelTabs() (tabs []PanelTab, front string) {
	s.panelRoot()
	i, cwd := &s.insp, s.folder()
	var open []PanelTab
	for _, f := range s.fileHeader(cwd).Tabs {
		open = append(open, PanelTab{TabFiles + ":" + f.ID, TabFiles, f.Name, f.ID, fileIcon(filepath.Base(f.ID))})
	}
	terminal, browser := "", ""
	if p := s.terminalPane(); p != nil {
		for _, t := range p.Tabs {
			open = append(open, PanelTab{ID: TabTerminal + ":" + t.ID, Kind: TabTerminal, Name: t.Name})
		}
		terminal = p.Active
	}
	web := s.browserPane()
	for n, t := range web.Tabs {
		row := PanelTab{ID: TabBrowser + ":" + strconv.Itoa(t.ID), Kind: TabBrowser, Name: t.Title, Tip: t.Title}
		if t.URL != blankPage {
			row.Tip += "\n" + t.URL
		}
		open = append(open, row)
		if n == web.Tab {
			browser = strconv.Itoa(t.ID)
		}
	}
	switch i.tab = or(i.tab, TabChanges); {
	case i.tab == TabTerminal && terminal == "", i.tab == TabBrowser && browser == "", i.tab == TabNew && !slices.Contains(i.fresh, i.blank):
		i.tab = TabChanges
	}
	switch i.tab {
	case TabFiles:
		if front = TabFiles + ":" + i.picked; i.picked == "" { // the folder alone
			front = TabFiles
			open = append(open, PanelTab{ID: TabFiles, Kind: TabFiles, Name: locales.TabFiles()})
		}
	case TabTerminal:
		front = TabTerminal + ":" + terminal
	case TabBrowser:
		front = TabBrowser + ":" + browser
	case TabNew:
		front = TabNew + ":" + strconv.Itoa(i.blank)
	default:
		front = i.tab
	}
	for _, n := range i.fresh {
		open = append(open, PanelTab{ID: TabNew + ":" + strconv.Itoa(n), Kind: TabNew, Name: locales.NewTab()})
	}

	if i.order == nil {
		i.order = map[string][]string{}
	}
	at := func(id string) int { return slices.IndexFunc(open, func(t PanelTab) bool { return t.ID == id }) }
	order := i.order[i.root]
	for _, t := range open {
		if slices.Contains(order, t.ID) {
			continue
		}
		// What was opened from an empty tab, or from the folder, takes its place.
		n := slices.IndexFunc(order, func(id string) bool { return (strings.HasPrefix(id, TabNew+":") || id == TabFiles) && at(id) < 0 })
		if n < 0 {
			order = append(order, t.ID)
		} else {
			order[n] = t.ID
		}
	}
	order = slices.DeleteFunc(order, func(id string) bool { return at(id) < 0 })
	i.order[i.root] = order
	tabs = append(tabs, PanelTab{ID: TabChanges, Kind: TabChanges, Name: locales.Changes()})
	for _, id := range order {
		tabs = append(tabs, open[at(id)])
	}
	return tabs, front
}

// beside is the tab to show once id is closed: none while another is in
// front.
func (s *Store) beside(id string) string {
	tabs, front := s.panelTabs()
	n := slices.IndexFunc(tabs, func(t PanelTab) bool { return t.ID == id })
	if n < 1 || id != front {
		return ""
	}
	if n+1 < len(tabs) {
		return tabs[n+1].ID
	}
	return tabs[n-1].ID
}

// selectTab puts the tab id in front; "" leaves it as it is.
func (s *Store) selectTab(id string) ([]proto.Command, error) {
	if id == "" {
		return nil, nil
	}
	tabs, _ := s.panelTabs()
	if !slices.ContainsFunc(tabs, func(t PanelTab) bool { return t.ID == id }) {
		return nil, errNoRequest
	}
	kind, name, _ := strings.Cut(id, ":")
	s.insp.tab = kind
	switch {
	case kind == TabNew:
		s.insp.blank, _ = strconv.Atoi(name)
	case kind == TabFiles && name != "":
		return nil, s.pickFile(name)
	case kind == TabTerminal:
		return nil, s.terminalAction("select", name)
	case kind == TabBrowser:
		n, _ := strconv.Atoi(name)
		return s.browse("select", slices.IndexFunc(s.browserPane().Tabs, func(t BrowserTabRow) bool { return t.ID == n }), "")
	}
	return nil, nil
}

// closeTab closes the tab id and shows the one beside it. The changes stay.
func (s *Store) closeTab(id string) ([]proto.Command, error) {
	kind, name, _ := strings.Cut(id, ":")
	switch {
	case kind == TabNew:
		next, at := s.beside(id), name
		s.insp.fresh = slices.DeleteFunc(s.insp.fresh, func(n int) bool { return strconv.Itoa(n) == at })
		return s.selectTab(next)
	case id == TabFiles:
		return s.selectTab(s.beside(id))
	case kind == TabFiles:
		return s.closeFile(name)
	case kind == TabTerminal:
		return nil, s.terminalAction("close", name)
	case kind == TabBrowser:
		n, _ := strconv.Atoi(name)
		return s.browse("close", slices.IndexFunc(s.browserPane().Tabs, func(t BrowserTabRow) bool { return t.ID == n }), "")
	}
	return nil, errNoRequest
}

// closedTab remembers what kind of tab was closed, for ⇧⌘T.
func (i *inspector) closedTab(kind string) {
	i.closed = append(i.closed, kind)
	if len(i.closed) > 20 {
		i.closed = i.closed[len(i.closed)-20:]
	}
}

// reopenTab brings back the tab closed last.
func (s *Store) reopenTab() ([]proto.Command, error) {
	i := &s.insp
	if len(i.closed) == 0 {
		return nil, nil
	}
	kind := i.closed[len(i.closed)-1]
	i.closed = i.closed[:len(i.closed)-1]
	switch kind {
	case TabFiles:
		if n := len(i.closedFiles); n > 0 {
			path := i.closedFiles[n-1]
			i.closedFiles = i.closedFiles[:n-1]
			s.front(TabFiles)
			return nil, s.pickFile(path)
		}
	case TabBrowser:
		if n := len(i.closedURLs); n > 0 {
			address := i.closedURLs[n-1]
			i.closedURLs = i.closedURLs[:n-1]
			return s.browse("page", 0, address)
		}
	case TabTerminal:
		return nil, s.reopenClosedTerminal()
	}
	return nil, nil
}

var servedAt = regexp.MustCompile(`https?://(?:localhost|127\.0\.0\.1|\[::1\])(?::\d+)?(?:/[^\s"'<>)\]]*)?`)

const maxPageRows = 5

func (s *Store) newTabPane() *NewTabPane {
	p := &NewTabPane{Running: []PageRow{}, Files: []string{}, Recent: []PageRow{}}
	c := s.c
	if slices.ContainsFunc(c.Jobs[s.currentID()], proto.Job.Running) {
		// A command says where it serves in what it prints, read by a later call.
		for n := len(c.Entries) - 1; n >= 0 && len(p.Running) < 3; n-- {
			if c.Entries[n].Role != client.Tool {
				continue
			}
			for _, u := range servedAt.FindAllString(c.Entries[n].Output, 8) {
				u = strings.TrimRight(u, "/.,;")
				if !slices.ContainsFunc(p.Running, func(r PageRow) bool { return r.URL == u }) && len(p.Running) < 3 {
					p.Running = append(p.Running, PageRow{u, tabTitle(u)})
				}
			}
		}
	}
	rel := relTo(s.folder())
	for _, f := range c.Workspace.Files {
		if path := rel(f.Path); !filepath.IsAbs(path) && !f.Binary && len(p.Files) < maxPageRows {
			p.Files = append(p.Files, path)
		}
	}
	if c.Settings != nil {
		for _, r := range c.Settings.BrowserRecent {
			if len(p.Recent) < maxPageRows {
				p.Recent = append(p.Recent, PageRow{r.URL, or(r.Title, tabTitle(r.URL))})
			}
		}
	}
	return p
}

// seen puts a page first among the recent ones; it reports whether that
// changes them.
func seen(set *proto.Settings, address, title string) bool {
	if !strings.HasPrefix(address, "http") || len(set.BrowserRecent) > 0 && set.BrowserRecent[0] == (proto.RecentPage{URL: address, Title: title}) {
		return false
	}
	recent := slices.DeleteFunc(slices.Clone(set.BrowserRecent), func(r proto.RecentPage) bool { return r.URL == address })
	set.BrowserRecent = slices.Insert(recent, 0, proto.RecentPage{URL: address, Title: title})
	if len(set.BrowserRecent) > 20 {
		set.BrowserRecent = set.BrowserRecent[:20]
	}
	return true
}

// SelectTab puts a tab of the panel in front.
func (v *Versta) SelectTab(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.selectTab(id) })
}

// CloseTab closes a tab of the panel.
func (v *Versta) CloseTab(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.closeTab(id) })
}

// TabMatches is what fits what is typed in an empty tab. Address is where
// it leads when it is an address itself.
type TabMatches struct {
	Address string    `json:"address,omitempty"`
	Files   []string  `json:"files"`
	Pages   []PageRow `json:"pages"`
}

// FindTabs lists what a new tab could show for query.
func (v *Versta) FindTabs(query string) TabMatches {
	m := TabMatches{Files: []string{}, Pages: []PageRow{}}
	query = strings.TrimSpace(query)
	if query == "" {
		return m
	}
	var cwd string
	v.s.call(func() {
		cwd = v.s.folder()
		if v.s.c.Settings == nil {
			return
		}
		q := strings.ToLower(query)
		for _, r := range v.s.c.Settings.BrowserRecent {
			if len(m.Pages) < maxPageRows && strings.Contains(strings.ToLower(r.URL+" "+r.Title), q) {
				m.Pages = append(m.Pages, PageRow{r.URL, or(r.Title, tabTitle(r.URL))})
			}
		}
	})
	if u, err := webAddress(query); err == nil && u != searchURL(query) {
		m.Address = u
	}
	if cwd != "" {
		m.Files = append(m.Files, searchProjectFiles(cwd, query, 8)...)
	}
	return m
}

// RunInTerminal runs a command in a new terminal of the panel.
func (v *Versta) RunInTerminal(command string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if command = strings.TrimSpace(command); command == "" || s.folder() == "" {
			return nil, errNoRequest
		}
		s.front(TabTerminal)
		if err := s.terminalAction("new", ""); err != nil {
			return nil, err
		}
		if sh, ok := s.terms.live.Load(s.terms.layouts[s.currentID()].Active); ok {
			go typeAtPrompt(sh.(Shell), command+"\r")
		}
		return nil, nil
	})
}
