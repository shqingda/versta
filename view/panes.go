package view

import (
	"bytes"
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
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
	TabNew      = "new" // empty, to open something in
)

const blankPage = "about:blank"

var inspectorTabs = []string{TabChanges, TabFiles, TabTerminal, TabBrowser, TabNew}

// FilesPane is the session's folder as a tree, and the file picked in it.
type FilesPane struct {
	Tabs       []Option  `json:"tabs,omitempty"`
	TreeHidden bool      `json:"treeHidden,omitempty"`
	Rows       []FileRow `json:"rows"`
	// More is the tree having been cut at maxTreeRows.
	More bool         `json:"more,omitempty"`
	File *FilePreview `json:"file,omitempty"`
	// Jump is the line a link asked for last.
	Jump *FileJump `json:"jump,omitempty"`
}

// FileJump is a line (from 1) of a file to show; Rev is new for each.
type FileJump struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Rev  int    `json:"rev"`
}

// FileRow is a file or folder of the tree; Path is relative to the
// session's folder, Depth how far in it is.
type FileRow struct {
	Icon  string `json:"icon,omitempty"`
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
	Loading   bool     `json:"loading,omitempty"`
	Failed    bool     `json:"failed,omitempty"`
	HTML      bool     `json:"html,omitempty"`
	Markdown  bool     `json:"markdown,omitempty"`
	Source    bool     `json:"source,omitempty"`
	ImageData string   `json:"imageData,omitempty"`
	Path      string   `json:"path"`
	Lines     []string `json:"lines"`
	// Toks color the lines by their syntax, by index; empty for a plain
	// line, none when the file has no language.
	Toks [][]Tok `json:"toks,omitempty"`
	// Note says the file is binary, too big or unreadable, or cut.
	Note string `json:"note,omitempty"`
}

// BrowserPane is the inspector's browser: its tabs, the one in front, and
// the address it shows.
type BrowserPane struct {
	Tabs []BrowserTabRow `json:"tabs"`
	Tab  int             `json:"tab"`
	URL  string          `json:"url"`
	// Native is the app showing the page over the panel, which then can go
	// Back and Forward; Err is why it shows none.
	Native  bool   `json:"native,omitempty"`
	Back    bool   `json:"back,omitempty"`
	Forward bool   `json:"forward,omitempty"`
	Loading bool   `json:"loading,omitempty"`
	Err     string `json:"err,omitempty"`
	// Marking is the user marking the page in front.
	Marking bool `json:"marking,omitempty"`
}

// BrowserTabRow is a tab. ID stays while others come and go; Title is the
// page's, or its address without the scheme; Site is the address's host.
type BrowserTabRow struct {
	ID    int    `json:"id"`
	Site  string `json:"site,omitempty"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

// Bounds of what the files tab reads.
const (
	maxTreeRows  = 2000
	maxFileBytes = 512 << 10
)

// hiddenNames are left out of the tree.
var hiddenNames = []string{".git", ".DS_Store", "node_modules", ".gocache", ".cache", "__pycache__"}

var searchIgnoredDirs = map[string]bool{
	".git": true, ".DS_Store": true, "node_modules": true,
	".gocache": true, ".cache": true, ".tmp": true,
	"dist": true, "build": true, "out": true, "target": true, "coverage": true, "vendor": true,
	".next": true, ".nuxt": true, ".output": true, ".svelte-kit": true, ".angular": true,
	".turbo": true, ".vite": true, ".parcel-cache": true,
	".venv": true, "venv": true, "__pycache__": true, ".pytest_cache": true, ".mypy_cache": true, ".ruff_cache": true,
	".gradle": true, ".idea": true, ".pnpm-store": true, ".yarn": true,
}

func isSearchIgnoredPath(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if searchIgnoredDirs[seg] {
			return true
		}
	}
	return false
}

// searchProjectFiles returns up to limit relative file paths matching query
// (case-insensitive). In Git repositories it uses `git ls-files -co --exclude-standard`
// so .gitignore rules (like .gocache, node_modules, build artifacts) are respected.
func searchProjectFiles(root, query string, limit int) []string {
	if root == "" || limit <= 0 {
		return []string{}
	}
	q := strings.ToLower(strings.TrimSpace(query))
	var baseMatches, pathMatches []string

	// Fast path for Git repos: respects .gitignore and skips untracked caches.
	ctx, cancel := context.WithTimeout(context.Background(), 800*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "ls-files", "-co", "-z", "--exclude-standard")
	cmd.Dir = root
	if out, err := cmd.Output(); err == nil {
		raw := strings.TrimSuffix(string(out), "\x00")
		if raw != "" {
			for _, child := range strings.Split(raw, "\x00") {
				if child == "" || isSearchIgnoredPath(child) {
					continue
				}
				if q == "" {
					baseMatches = append(baseMatches, child)
					if len(baseMatches) >= limit {
						break
					}
					continue
				}
				base := filepath.Base(child)
				if strings.Contains(strings.ToLower(base), q) {
					baseMatches = append(baseMatches, child)
					if len(baseMatches) >= limit {
						break
					}
				} else if len(pathMatches) < limit && strings.Contains(strings.ToLower(child), q) {
					pathMatches = append(pathMatches, child)
				}
			}
			res := append(baseMatches, pathMatches...)
			if len(res) > limit {
				res = res[:limit]
			}
			if res == nil {
				return []string{}
			}
			return res
		}
	}

	visited := 0
	const maxVisited = 2500
	allowDot := strings.HasPrefix(q, ".")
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
			if searchIgnoredDirs[name] || (e.IsDir() && strings.HasPrefix(name, ".") && !allowDot) {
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

func fileIcon(name string) string {
	name = strings.ToLower(name)
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	if strings.HasSuffix(stem, "_test") || strings.HasSuffix(stem, ".test") || strings.HasSuffix(stem, ".spec") {
		return "test"
	}
	switch name {
	case "makefile", "dockerfile", ".gitignore", ".env", "go.mod", "go.sum", "bun.lock":
		return "config"
	case "readme", "license":
		return "doc"
	}
	switch filepath.Ext(name) {
	case ".go", ".rs", ".c", ".h", ".cpp", ".swift", ".java", ".kt", ".py", ".rb", ".js", ".ts", ".tsx", ".jsx", ".vue", ".css", ".html", ".sql":
		return "code"
	case ".sh", ".bash", ".zsh", ".fish":
		return "shell"
	case ".toml", ".yaml", ".yml", ".ini", ".conf", ".lock":
		return "config"
	case ".json", ".jsonc", ".jsonl":
		return "data"
	case ".md", ".markdown", ".mdown", ".mkd", ".mdx", ".txt", ".rst", ".pdf":
		return "doc"
	case ".svg", ".jpg", ".jpeg", ".png", ".webp", ".gif", ".ico":
		return "image"
	}
	return ""
}

// fileHeader captures the tabs and selection before starting any I/O.
func (s *Store) fileHeader(root string) *FilesPane {
	s.fileRoot(root)
	p := &FilesPane{Rows: []FileRow{}, TreeHidden: s.insp.treeHidden, Jump: s.insp.jumpLine}
	named := map[string]int{}
	for _, path := range s.insp.fileTabs {
		named[filepath.Base(path)]++
	}
	for _, path := range s.insp.fileTabs {
		name := filepath.Base(path)
		if dir := filepath.Dir(path); named[name] > 1 && dir != "." {
			name = filepath.Join(filepath.Base(dir), name) // tells two main.go apart
		}
		p.Tabs = append(p.Tabs, Option{ID: path, Name: name})
	}
	return p
}

func (s *Store) filesPane(root string) *FilesPane {
	p := s.fileHeader(root)
	scanTree(context.Background(), root, s.insp.opened, s.insp.picked, p)
	if path := s.insp.picked; path != "" {
		p.File = readPreview(root, path, s.insp.sourceFiles[path])
	}
	return p
}

func scanTree(ctx context.Context, root string, opened map[string]bool, picked string, p *FilesPane) {
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		if ctx.Err() != nil {
			return
		}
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
			if ctx.Err() != nil {
				return
			}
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
			r := FileRow{Path: path, Name: e.Name(), Depth: depth, Dir: dir, Open: dir && opened[path], Picked: path == picked}
			if !dir {
				r.Icon = fileIcon(r.Name)
			}
			p.Rows = append(p.Rows, r)
			if r.Open {
				walk(path, depth+1)
			}
		}
	}
	walk("", 0)
}

// readPreview reads the file rel of root as text.
func readPreview(root, rel string, source bool) *FilePreview {
	return loadPreview(root, rel, source, nil)
}

func loadPreview(root, rel string, source bool, plain func(*FilePreview) bool) *FilePreview {
	f := &FilePreview{Path: rel, Lines: []string{}}
	dir, err := os.OpenRoot(root)
	if err != nil {
		f.Failed = true
		f.Note = locales.FileUnreadable()
		return f
	}
	defer dir.Close()
	info, err := dir.Stat(rel)
	if err != nil || !info.Mode().IsRegular() {
		f.Failed = true
		f.Note = locales.FileUnreadable()
		return f
	}
	fh, err := dir.Open(rel)
	if err != nil {
		f.Failed = true
		f.Note = locales.FileUnreadable()
		return f
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, maxFileBytes+1))
	if err != nil {
		f.Failed = true
		f.Note = locales.FileUnreadable()
		return f
	}
	cut := len(b) > maxFileBytes
	if cut {
		b = trimRune(b[:maxFileBytes])
	}
	if bytes.IndexByte(b[:min(len(b), 8000)], 0) >= 0 || !utf8.Valid(trimRune(b)) {
		if mime := http.DetectContentType(b); strings.HasPrefix(mime, "image/") {
			if full, err := io.ReadAll(io.NewSectionReader(fh, 0, (10<<20)+1)); err == nil && len(full) <= 10<<20 {
				f.ImageData = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(full)
				return f
			}
		}
		f.Note = locales.FileBinary()
		return f
	}
	f.Lines = strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	if cut {
		if len(f.Lines) > 1 && !bytes.HasSuffix(b, []byte("\n")) {
			f.Lines = f.Lines[:len(f.Lines)-1]
		}
		f.Note = locales.FileCut()
	}
	switch strings.ToLower(filepath.Ext(rel)) {
	case ".svg":
		if !cut {
			f.Source = source
			if !source {
				f.ImageData = svgData(string(b))
				return f
			}
		}
	case ".html", ".htm":
		if !cut {
			f.HTML, f.Source = true, source
			if !source {
				return f
			}
		}
	case ".md", ".markdown", ".mdown", ".mkd":
		f.Markdown, f.Source = true, source
		if !source {
			return f
		}
	}
	if plain != nil && len(b) <= maxHighlightBytes {
		snapshot := *f
		if !plain(&snapshot) {
			return f
		}
	}
	if hl := highlight(rel, strings.Join(f.Lines, "\n")); hl != nil {
		f.Toks = make([][]Tok, len(f.Lines))
		for i, l := range f.Lines {
			f.Toks[i] = colored(hl, i, l)
		}
	}
	return f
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

// fileRoot has the file tabs and expanded folders be those of a project.
func (s *Store) fileRoot(root string) {
	i := &s.insp
	if i.fileRoot == root {
		return
	}
	if i.roots == nil {
		i.roots = map[string]openFiles{}
	}
	i.roots[i.fileRoot] = i.openFiles
	i.fileRoot, i.openFiles = root, i.roots[root]
	i.files = nil
}

func (v *Versta) ShowMarkdownSource(path string, source bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		i := &v.s.insp
		if i.picked != path || i.files == nil || i.files.File == nil || (!i.files.File.Markdown && !i.files.File.HTML && !strings.EqualFold(filepath.Ext(path), ".svg")) {
			return nil, errNoRequest
		}
		if i.sourceFiles == nil {
			i.sourceFiles = map[string]bool{}
		}
		i.sourceFiles[path] = source
		i.filesDirty = true
		return nil, nil
	})
}

func (v *Versta) ToggleFileTree() error {
	return v.s.act(func() ([]proto.Command, error) {
		i := &v.s.insp
		i.treeHidden = i.picked != "" && !i.treeHidden
		if i.files != nil {
			next := *i.files
			next.TreeHidden = i.treeHidden
			i.files = &next
		}
		return nil, nil
	})
}

func (v *Versta) CloseFile(path string) error {
	return v.s.act(func() ([]proto.Command, error) {
		return v.s.closeFile(path)
	})
}

func (s *Store) closeFile(path string) ([]proto.Command, error) {
	i := &s.insp
	n := slices.Index(i.fileTabs, path)
	if n < 0 {
		return nil, nil
	}
	next := s.beside(TabFiles + ":" + path)
	i.filesDirty = true
	delete(i.sourceFiles, path)
	i.fileTabs = slices.Delete(i.fileTabs, n, n+1)
	i.closedTab(TabFiles)
	i.closedFiles = append(i.closedFiles, path)
	if len(i.closedFiles) > 20 {
		i.closedFiles = i.closedFiles[len(i.closedFiles)-20:]
	}
	if len(i.fileTabs) == 0 {
		i.treeHidden = false
		i.picked = ""
	} else if path == i.picked {
		i.picked = i.fileTabs[min(n, len(i.fileTabs)-1)]
	}
	return s.selectTab(next)
}

// pickFile shows the file rel, or none with "".
func (s *Store) pickFile(rel string) error {
	if rel == "" {
		_, err := s.closeFile(s.insp.picked)
		return err
	}
	rel, ok := inside(rel)
	if !ok {
		return errNoRequest
	}
	if s.c.Current != nil {
		s.fileRoot(s.c.Current.Cwd)
	}
	if !slices.Contains(s.insp.fileTabs, rel) {
		s.insp.fileTabs = append(s.insp.fileTabs, rel)
	}
	for dir := filepath.Dir(rel); dir != "."; dir = filepath.Dir(dir) {
		_ = s.openTreeFolder(dir, true)
	}
	s.insp.filesDirty = true
	s.insp.picked = rel
	return nil
}

// openFileLink shows what a link of a reply points to: a file of the
// session's folder in the files tab, anything else in Finder. It opens
// nothing by itself, since a reply can name any file.
func (s *Store) openFileLink(path string, line int) ([]proto.Command, error) {
	c := s.c.Current
	if c == nil {
		return nil, errNoSession
	}
	if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(path, "~/") {
		path = filepath.Join(home, path[2:])
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(c.Cwd, path)
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, errorString(locales.FileUnreadable())
	}
	rel, err := filepath.Rel(c.Cwd, path)
	if err == nil {
		rel, ok := inside(rel)
		if ok && info.Mode().IsRegular() {
			cmds, err := s.showTab(TabFiles)
			if err != nil {
				return nil, err
			}
			if line > 0 {
				s.insp.jumpLines++
				s.insp.jumpLine = &FileJump{Path: rel, Line: line, Rev: s.insp.jumpLines}
			}
			return cmds, s.pickFile(rel)
		}
		if ok && info.IsDir() {
			cmds, err := s.showTab(TabFiles)
			if err != nil {
				return nil, err
			}
			s.insp.filesDirty = true
			for dir := rel; dir != "."; dir = filepath.Dir(dir) {
				if err := s.openTreeFolder(dir, true); err != nil {
					return cmds, err
				}
			}
			return cmds, nil
		}
	}
	return nil, exec.Command("open", "-R", path).Start()
}

// pages are where the tabs of the session's folder stand in the settings,
// and front is the place among them of the one in front, -1 without any.
func (s *Store) pages() (pages []int, front int) {
	set, w, cwd := s.c.Settings, &s.web, s.folder()
	if set == nil {
		return nil, -1
	}
	w.sync(len(set.BrowserTabs))
	front = -1
	for i := range set.BrowserTabs {
		if i < len(set.BrowserDirs) && set.BrowserDirs[i] != "" && set.BrowserDirs[i] != cwd {
			continue
		}
		if w.ids[i] == w.at[cwd] || w.at[cwd] == 0 && i == set.BrowserTab {
			front = len(pages)
		}
		pages = append(pages, i)
	}
	if front < 0 {
		front = len(pages) - 1
	}
	return pages, front
}

// browserPane is the browser's tabs of the session's folder, as the
// settings keep them.
func (s *Store) browserPane() *BrowserPane {
	p := &BrowserPane{Tabs: []BrowserTabRow{}, Native: s.web.pane != nil}
	pages, front := s.pages()
	for _, i := range pages {
		u := s.c.Settings.BrowserTabs[i]
		p.Tabs = append(p.Tabs, BrowserTabRow{ID: s.web.ids[i], URL: u, Title: or(s.web.titles[u], tabTitle(u)), Site: site(u)})
	}
	if front < 0 {
		return p
	}
	p.Tab = front
	at := p.Tabs[front]
	p.URL = at.URL
	if t := s.web.tabs[at.ID]; p.Native && t != nil {
		p.Back, p.Forward, p.Loading, p.Err = t.state.Back, t.state.Forward, t.state.Loading, t.state.Err
		p.Marking = s.web.local.mark != nil && s.web.local.mark.tab == at.ID
	}
	return p
}

// site is what tells whose page an address is: "example.com".
func site(u string) string {
	if file, ok := pageFile(u); ok {
		return filepath.Base(file)
	}
	p, err := url.Parse(u)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(p.Host, "www.")
}

func tabTitle(u string) string {
	if u == blankPage {
		return locales.NewTab()
	}
	if file, ok := pageFile(u); ok {
		return filepath.Base(file)
	}
	if p, err := url.Parse(u); err == nil && p.Host != "" {
		return strings.TrimSuffix(p.Host+p.EscapedPath(), "/")
	}
	return u
}

// browse changes the browser's tabs of the session's folder: go loads an
// address in the one in front (a new one when there is none), "new" opens a
// tab, "close" and "select" act on tab i of them.
func (s *Store) browse(op string, i int, address string) ([]proto.Command, error) {
	if s.c.Settings == nil {
		return nil, errNoRequest
	}
	set := *s.c.Settings
	set.Quiet, set.Rules = slices.Clone(set.Quiet), slices.Clone(set.Rules)
	tabs, dirs := slices.Clone(set.BrowserTabs), make([]string, len(set.BrowserTabs))
	copy(dirs, set.BrowserDirs)
	cwd, w := s.folder(), &s.web
	for n := range dirs { // kept from before: they stay where they are seen first
		dirs[n] = or(dirs[n], cwd)
	}
	pages, front := s.pages()
	if s.c.Phase != client.Ready {
		return nil, client.ErrNotReady
	}
	cur := -1 // in the settings
	if front >= 0 {
		cur = pages[front]
	}
	add := func(u string) {
		tabs, dirs = append(tabs, u), append(dirs, cwd)
		cur = len(tabs) - 1
	}
	next := ""
	switch op {
	case "go":
		u, err := webAddress(address)
		if err != nil {
			return nil, err
		}
		if _, ok := pageFile(address); ok && cur >= 0 && tabs[cur] == address {
			u = address // left as it was
		}
		if cur < 0 {
			add(u)
		} else {
			tabs[cur] = u
		}
		if w.sync(len(tabs)); w.pane != nil {
			w.pane.Load(w.ids[cur], w.load(w.ids[cur], u))
		}
		s.front(TabBrowser)
	case "page": // one that was open, or of the user's own, which OpenPage vouches for
		n := slices.IndexFunc(pages, func(n int) bool { return tabs[n] == address })
		if n < 0 {
			add(address)
		} else {
			cur = pages[n]
		}
		s.front(TabBrowser)
	case "new":
		u := blankPage
		if address != "" {
			var err error
			if u, err = webAddress(address); err != nil {
				return nil, err
			}
		}
		add(u)
		s.front(TabBrowser)
	case "close":
		if i < 0 || i >= len(pages) {
			return nil, errNoRequest
		}
		n := pages[i]
		id := w.ids[n]
		next = s.beside(TabBrowser + ":" + strconv.Itoa(id))
		if closed := tabs[n]; closed != blankPage {
			s.insp.closedTab(TabBrowser)
			s.insp.closedURLs = append(s.insp.closedURLs, closed)
			if len(s.insp.closedURLs) > 20 {
				s.insp.closedURLs = s.insp.closedURLs[len(s.insp.closedURLs)-20:]
			}
		}
		tabs, dirs = slices.Delete(tabs, n, n+1), slices.Delete(dirs, n, n+1)
		w.close(id)
		w.ids = slices.Delete(w.ids, n, n+1)
		if cur == n { // the one after it, or before it when it was the last
			pages = slices.Delete(slices.Clone(pages), i, i+1)
			if cur = -1; len(pages) > 0 {
				if i < len(pages) {
					cur = pages[i] - 1
				} else {
					cur = pages[i-1]
				}
			}
		} else if cur > n {
			cur--
		}
	case "select":
		if i < 0 || i >= len(pages) {
			return nil, errNoRequest
		}
		cur = pages[i]
	default:
		return nil, errNoRequest
	}
	w.sync(len(tabs))
	if w.at == nil {
		w.at = map[string]int{}
	}
	if delete(w.at, cwd); cur >= 0 {
		w.at[cwd] = w.ids[cur]
	}
	set.BrowserTabs, set.BrowserDirs, set.BrowserTab = tabs, dirs, max(cur, 0)
	cmds, err := s.c.SaveSettings(set)
	s.showWeb()
	if err != nil || next == "" {
		return cmds, err
	}
	more, err := s.selectTab(next)
	return append(cmds, more...), err
}
