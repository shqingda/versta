package view

import (
	"bytes"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// The inspector's tabs.
const (
	TabChanges  = "changes"
	TabFiles    = "files"
	TabTerminal = "terminal"
	TabBrowser  = "browser"
)

var inspectorTabs = []string{TabChanges, TabFiles, TabTerminal, TabBrowser}

// FilesPane is the session's folder as a tree, and the file picked in it.
type FilesPane struct {
	Rows []FileRow `json:"rows"`
	// More is the tree having been cut at maxTreeRows.
	More bool         `json:"more,omitempty"`
	File *FilePreview `json:"file,omitempty"`
}

// FileRow is a file or folder of the tree; Path is relative to the
// session's folder, Depth how far in it is.
type FileRow struct {
	Path  string `json:"path"`
	Name  string `json:"name"`
	Depth int    `json:"depth"`
	Dir   bool   `json:"dir,omitempty"`
	Open  bool   `json:"open,omitempty"`
	// Picked is the file shown.
	Picked bool `json:"picked,omitempty"`
}

// FilePreview is the text of a file, or why it is not shown.
type FilePreview struct {
	Path  string   `json:"path"`
	Lines []string `json:"lines"`
	// Toks color the lines by their syntax, by index; empty for a plain
	// line, none when the file has no language.
	Toks [][]Tok `json:"toks,omitempty"`
	// Note says the file is binary, too big or unreadable, or cut.
	Note string `json:"note,omitempty"`
}

// TerminalPane is the commands the session ran, the user's and the
// agent's, oldest first.
type TerminalPane struct {
	Runs []TerminalRun `json:"runs"`
	// CanRun is the session taking a command now.
	CanRun bool `json:"canRun"`
}

// TerminalRun is one command and what it printed.
type TerminalRun struct {
	ID          string  `json:"id"`
	Command     string  `json:"command"`
	CommandToks []Tok   `json:"commandToks,omitempty"`
	Output      string  `json:"output,omitempty"`
	OutputToks  [][]Tok `json:"outputToks,omitempty"`
	Running     bool    `json:"running,omitempty"`
	Failed      bool    `json:"failed,omitempty"`
	// Mine is a command the user typed, not the agent's.
	Mine bool `json:"mine,omitempty"`
}

// BrowserPane is the inspector's browser: its tabs, the one in front, and
// the address it shows.
type BrowserPane struct {
	Tabs []BrowserTabRow `json:"tabs"`
	Tab  int             `json:"tab"`
	URL  string          `json:"url"`
}

// BrowserTabRow is a tab; Title is its address without the scheme.
type BrowserTabRow struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// Bounds of what the files tab reads.
const (
	maxTreeRows  = 2000
	maxFileBytes = 256 << 10
	maxRunOutput = 400
)

// hiddenNames are left out of the tree.
var hiddenNames = []string{".git", ".DS_Store", "node_modules"}

// searchProjectFiles walks root (skipping hiddenNames and build dirs) and
// returns up to limit relative file paths matching query (case-insensitive).
func searchProjectFiles(root, query string, limit int) []string {
	if root == "" || limit <= 0 {
		return []string{}
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var baseMatches, pathMatches []string
	visited := 0
	const maxVisited = 2500
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		if depth > 8 || visited >= maxVisited || len(baseMatches) >= limit {
			return
		}
		dir := root
		if rel != "" {
			dir = filepath.Join(root, rel)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if visited >= maxVisited || len(baseMatches) >= limit {
				return
			}
			name := e.Name()
			if slices.Contains(hiddenNames, name) || name == "dist" || name == "build" || name == ".next" {
				continue
			}
			visited++
			child := name
			if rel != "" {
				child = rel + "/" + name
			}
			if e.IsDir() {
				walk(child, depth+1)
				continue
			}
			if q == "" {
				baseMatches = append(baseMatches, child)
				continue
			}
			if strings.Contains(strings.ToLower(name), q) {
				baseMatches = append(baseMatches, child)
			} else if len(pathMatches) < limit && strings.Contains(strings.ToLower(child), q) {
				pathMatches = append(pathMatches, child)
			}
		}
	}
	walk("", 0)
	out := append(baseMatches, pathMatches...)
	if len(out) > limit {
		out = out[:limit]
	}
	if out == nil {
		return []string{}
	}
	return out
}

// filesPane reads the tree under root, the folders the user opened shown.
func (s *Store) filesPane(root string) *FilesPane {
	p := &FilesPane{Rows: []FileRow{}}
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		ents, err := os.ReadDir(filepath.Join(root, rel))
		if err != nil {
			return
		}
		slices.SortStableFunc(ents, func(a, b os.DirEntry) int {
			if a.IsDir() != b.IsDir() {
				if a.IsDir() {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(a.Name()), strings.ToLower(b.Name()))
		})
		for _, e := range ents {
			if slices.Contains(hiddenNames, e.Name()) {
				continue
			}
			if len(p.Rows) >= maxTreeRows {
				p.More = true
				return
			}
			path := filepath.Join(rel, e.Name())
			dir := e.IsDir()
			if e.Type()&os.ModeSymlink != 0 {
				if fi, err := os.Stat(filepath.Join(root, path)); err == nil {
					dir = fi.IsDir()
				}
			}
			r := FileRow{Path: path, Name: e.Name(), Depth: depth, Dir: dir, Open: dir && s.insp.opened[path], Picked: path == s.insp.picked}
			p.Rows = append(p.Rows, r)
			if r.Open {
				walk(path, depth+1)
			}
		}
	}
	walk("", 0)
	if s.insp.picked != "" {
		p.File = readPreview(root, s.insp.picked)
	}
	return p
}

// readPreview reads the file rel of root as text.
func readPreview(root, rel string) *FilePreview {
	f := &FilePreview{Path: rel, Lines: []string{}}
	b, err := readHead(filepath.Join(root, rel), maxFileBytes+1)
	if err != nil {
		f.Note = locales.FileUnreadable()
		return f
	}
	cut := len(b) > maxFileBytes
	if cut {
		b = b[:maxFileBytes]
	}
	if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 || !utf8.Valid(trimRune(b)) {
		f.Note = locales.FileBinary()
		return f
	}
	f.Lines = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if cut {
		f.Lines = f.Lines[:len(f.Lines)-1]
		f.Note = locales.FileCut()
	}
	if hl := highlight(rel, strings.Join(f.Lines, "\n")); hl != nil {
		f.Toks = make([][]Tok, len(f.Lines))
		for i, l := range f.Lines {
			f.Toks[i] = colored(hl, i, l)
		}
	}
	return f
}

func readHead(path string, n int) ([]byte, error) {
	fh, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	return io.ReadAll(io.LimitReader(fh, int64(n)))
}

// trimRune drops a rune cut at the end of b.
func trimRune(b []byte) []byte {
	for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return b
}

// inside is rel, cleaned, when it names something in its folder.
func inside(rel string) (string, bool) {
	rel = filepath.Clean(rel)
	if rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// openFolder opens or shuts the folder rel in the tree.
func (s *Store) openTreeFolder(rel string, open bool) error {
	rel, ok := inside(rel)
	if !ok {
		return errNoRequest
	}
	if s.insp.opened == nil {
		s.insp.opened = map[string]bool{}
	}
	if open {
		s.insp.opened[rel] = true
	} else {
		delete(s.insp.opened, rel)
	}
	return nil
}

// pickFile shows the file rel, or none with "".
func (s *Store) pickFile(rel string) error {
	if rel == "" {
		s.insp.picked = ""
		return nil
	}
	rel, ok := inside(rel)
	if !ok {
		return errNoRequest
	}
	s.insp.picked = rel
	return nil
}

// terminalPane is the session's commands.
func (s *Store) terminalPane() *TerminalPane {
	c := s.c
	p := &TerminalPane{Runs: []TerminalRun{}, CanRun: c.Phase == client.Ready && !c.Busy}
	for _, e := range c.Entries {
		if e.Role != client.Tool || e.Text != "shell" {
			continue
		}
		out := tail(e.Output, maxRunOutput)
		r := TerminalRun{
			ID:          "run" + strconv.Itoa(e.Key),
			Command:     e.Detail,
			CommandToks: highlightCommand(e.Detail),
			Output:      out,
			OutputToks:  highlightOutput(out),
			Running:     !e.Done,
			Failed:      e.Failed,
			Mine:        e.Typed,
		}
		p.Runs = append(p.Runs, r)
	}
	return p
}

// tail keeps the last n lines of s.
func tail(s string, n int) string {
	s = strings.TrimRight(s, "\n")
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return s
	}
	return locales.LinesAbove(len(lines)-n) + "\n" + strings.Join(lines[len(lines)-n:], "\n")
}

// browserPane is the browser's tabs, as the settings keep them.
func (s *Store) browserPane() *BrowserPane {
	p := &BrowserPane{Tabs: []BrowserTabRow{}}
	set := s.c.Settings
	if set == nil {
		return p
	}
	for _, u := range set.BrowserTabs {
		p.Tabs = append(p.Tabs, BrowserTabRow{URL: u, Title: tabTitle(u)})
	}
	if n := len(p.Tabs); n > 0 {
		p.Tab = min(max(set.BrowserTab, 0), n-1)
		p.URL = p.Tabs[p.Tab].URL
	}
	return p
}

func tabTitle(u string) string {
	if u == "about:blank" {
		return locales.NewTab()
	}
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return strings.TrimSuffix(p.Host+p.EscapedPath(), "/")
	}
	return u
}

// webAddress is what the user typed as an address: a scheme added, http
// for this machine and https for the rest.
func webAddress(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("no address")
	}
	if !strings.Contains(s, "://") {
		host := s
		if i := strings.IndexAny(host, "/?#"); i >= 0 {
			host = host[:i]
		}
		h := host
		if i := strings.LastIndex(h, ":"); i >= 0 {
			h = h[:i]
		}
		if h == "localhost" || h == "127.0.0.1" || h == "[::1]" || strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".test") {
			s = "http://" + s
		} else {
			s = "https://" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("not a web address: " + s)
	}
	return u.String(), nil
}

// browse changes the browser's tabs: go loads an address in the tab in
// front (a new one when there is none), "new" opens a tab, "close" and
// "select" act on tab i.
func (s *Store) browse(op string, i int, address string) ([]proto.Command, error) {
	if s.c.Settings == nil {
		return nil, errNoRequest
	}
	set := *s.c.Settings
	set.Quiet, set.Rules = slices.Clone(set.Quiet), slices.Clone(set.Rules)
	tabs := slices.Clone(set.BrowserTabs)
	cur := min(max(set.BrowserTab, 0), max(len(tabs)-1, 0))
	switch op {
	case "go":
		u, err := webAddress(address)
		if err != nil {
			return nil, err
		}
		if len(tabs) == 0 {
			tabs, cur = []string{u}, 0
		} else {
			tabs[cur] = u
		}
	case "new":
		u := "about:blank"
		if address != "" {
			var err error
			if u, err = webAddress(address); err != nil {
				return nil, err
			}
		}
		tabs = append(tabs, u)
		cur = len(tabs) - 1
	case "close":
		if i < 0 || i >= len(tabs) {
			return nil, errNoRequest
		}
		tabs = slices.Delete(tabs, i, i+1)
		if cur >= i && cur > 0 {
			cur--
		}
	case "select":
		if i < 0 || i >= len(tabs) {
			return nil, errNoRequest
		}
		cur = i
	default:
		return nil, errNoRequest
	}
	set.BrowserTabs, set.BrowserTab = tabs, cur
	return s.c.SaveSettings(set)
}
