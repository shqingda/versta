package view

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"html"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host/pages"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// HTML 预览：会话目录里的页面在浏览器标签里真正运行，回复下面有它的卡片，
// 页面上的标注放进输入框。标签里存 file:// 地址，端口每次启动都不同。

// maxPreviews is how many pages of a turn get a card.
const maxPreviews = 3

// pageWatch is how often the page in front is looked at for changes.
const pageWatch = time.Second

// localPages are the pages of the user's folders that the browser shows.
type localPages struct {
	server pages.Server
	shots  map[string]string // data URLs of what the pages looked like, by file
	revs   map[string]int    // counts the shots
	watch  *time.Timer
	mark   *marking
	closed atomic.Bool
}

// marking is the user marking a page to say what to change.
type marking struct {
	tab  int
	done chan pageMarks
}

type pageMarks struct {
	notes string
	shot  []byte
}

// PagePreview is what the card of a page shows: how it looked when it last
// ran, else its HTML to show without running it.
type PagePreview struct {
	Title string `json:"title"`
	Shot  string `json:"shot,omitempty"`
	HTML  string `json:"html,omitempty"`
}

func isPage(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".html" || ext == ".htm"
}

func pageURL(file string) string { return (&url.URL{Scheme: "file", Path: file}).String() }

// pageFile is the file of a tab that shows one.
func pageFile(address string) (string, bool) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "file" || u.Host != "" || !filepath.IsAbs(u.Path) {
		return "", false
	}
	return u.Path, true
}

// sessionPage is the HTML file path of the open session's folder.
func (s *Store) sessionPage(session, path string) (file, rel string, err error) {
	if err := s.isCurrent(session); err != nil {
		return "", "", err
	}
	rel, ok := s.inSession(path)
	if !ok || !isPage(rel) {
		return "", "", errNoRequest
	}
	return filepath.Join(s.c.Current.Cwd, rel), rel, nil
}

// inSession is path, absolute or not, relative to the open session's folder
// when it is in it.
func (s *Store) inSession(path string) (string, bool) {
	if filepath.IsAbs(path) {
		rel, err := filepath.Rel(s.c.Current.Cwd, path)
		if err != nil {
			return "", false
		}
		path = rel
	}
	return inside(path)
}

// OpenPage runs an HTML file of the session's folder in the browser beside
// it, in the tab that has it already if one does.
func (v *Versta) OpenPage(session, path string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		file, _, err := s.sessionPage(session, path)
		if err != nil {
			return nil, err
		}
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			return nil, errorString(locales.FileUnreadable())
		}
		if s.web.pane == nil {
			address, err := s.web.local.server.Address(file)
			if err != nil {
				return nil, err
			}
			return nil, openLink(address)
		}
		cmds, err := s.showTab(TabBrowser)
		if err != nil {
			return nil, err
		}
		more, err := s.browse("page", 0, pageURL(file))
		return append(cmds, more...), err
	})
}

// OpenOutside opens what a tab of the browser shows in the default browser.
func (v *Versta) OpenOutside(address string) error {
	file, ok := pageFile(address)
	if !ok {
		return openLink(address)
	}
	var known bool
	v.s.call(func() {
		known = v.s.c.Settings != nil && slices.Contains(v.s.c.Settings.BrowserTabs, address)
	})
	if !known {
		return errNoRequest
	}
	return v.s.web.local.openOutside(file)
}

// OpenPageOutside opens an HTML file of the session's folder in the default
// browser.
func (v *Versta) OpenPageOutside(session, path string) error {
	var file string
	var err error
	v.s.call(func() { file, _, err = v.s.sessionPage(session, path) })
	if err != nil {
		return err
	}
	return v.s.web.local.openOutside(file)
}

func (l *localPages) openOutside(file string) error {
	address, err := l.server.Address(file)
	if err != nil {
		return err
	}
	return openLink(address)
}

var pageTitle = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// PagePreview reads the card of an HTML file of the session's folder, nil
// when the file is gone.
func (v *Versta) PagePreview(session, path string) (*PagePreview, error) {
	var cwd, rel, shot, ran string
	var err error
	v.s.call(func() {
		var file string
		if file, rel, err = v.s.sessionPage(session, path); err == nil {
			cwd, shot, ran = v.s.c.Current.Cwd, v.s.web.local.shots[file], v.s.web.titles[pageURL(file)]
		}
	})
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return nil, nil
	}
	defer root.Close()
	if info, err := root.Stat(rel); err != nil || !info.Mode().IsRegular() {
		return nil, nil
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFileBytes))
	if err != nil {
		return nil, nil
	}
	p := &PagePreview{Title: filepath.Base(rel), Shot: shot}
	if m := pageTitle.FindSubmatch(b); m != nil {
		if title := plainLine(html.UnescapeString(string(m[1])), 120); title != "" {
			p.Title = title
		}
	}
	if shot != "" && ran != "" {
		p.Title = plainLine(ran, 120)
	}
	if shot == "" {
		p.HTML = strings.ToValidUTF8(string(b), "")
	}
	return p, nil
}

// previews are the cards of the pages a finished turn wrote, by what it
// changed and, for agents whose changes are not kept, by its calls.
func (t *transcript) previews(turn client.Turn, body []*client.Entry) {
	if t.c.Current == nil || t.c.Changes.Reverted[turn.Seq] {
		return
	}
	n := 0
	seen := map[string]bool{}
	add := func(path string) {
		if n == maxPreviews || !isPage(path) {
			return
		}
		rel, ok := t.s.inSession(path)
		if !ok || seen[rel] {
			return
		}
		seen[rel] = true
		n++
		file := filepath.Join(t.c.Current.Cwd, rel)
		t.add(Item{ID: "page:" + strconv.FormatInt(turn.Seq, 10) + ":" + rel, Kind: ItemPreview, TurnSeq: turn.Seq,
			Text: rel, Detail: strconv.Itoa(t.s.web.local.revs[file])})
	}
	for _, ch := range t.c.Changes.Turns {
		if ch.TurnSeq == turn.Seq && turn.Seq != 0 {
			for _, f := range ch.Files {
				add(f.Path)
			}
		}
	}
	for _, e := range body {
		if e.Role == client.Tool && e.Done && !e.Failed && !e.Skipped {
			if tc := t.call(e); tc.Kind == KindEdit {
				add(tc.Path)
			}
		}
	}
}

// lastPreviews keeps the card of a page only under the last turn that wrote it.
func lastPreviews(items []Item) []Item {
	seen := map[string]bool{}
	drop := map[int]bool{}
	for i := len(items) - 1; i >= 0; i-- {
		if items[i].Kind != ItemPreview {
			continue
		}
		if seen[items[i].Text] {
			drop[i] = true
		}
		seen[items[i].Text] = true
	}
	if len(drop) == 0 {
		return items
	}
	kept := items[:0]
	for i, it := range items {
		if !drop[i] {
			kept = append(kept, it)
		}
	}
	return kept
}

// frontPage is the file the tab in front shows, with the pane having it.
func (s *Store) frontPage() (string, *webTab) {
	t := s.web.tabs[s.web.front]
	if t == nil {
		return "", nil
	}
	file, _ := pageFile(t.url)
	return file, t
}

// watchPage loads the page in front again when its files change, while the
// browser is shown.
func (s *Store) watchPage(on bool) {
	l := &s.web.local
	if l.watch != nil {
		l.watch.Stop()
		l.watch = nil
	}
	if !on {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(pageWatch, func() {
		if l.closed.Load() {
			return
		}
		s.call(func() {
			if l.watch != timer {
				return
			}
			s.reloadChanged()
			timer.Reset(pageWatch)
		})
	})
	l.watch = timer
}

func (s *Store) reloadChanged() {
	file, _ := s.frontPage()
	// What is being marked must not go from under the marks.
	if file != "" && s.web.local.mark == nil && s.web.local.server.Changed(file) {
		s.web.pane.Step("reload")
	}
}

// pageLoaded keeps how the page looks, once it had a moment to draw.
func (s *Store) pageLoaded(id int, file string) {
	const settle = 700 * time.Millisecond
	time.AfterFunc(settle, func() {
		if s.web.local.closed.Load() {
			return
		}
		s.call(func() {
			front, t := s.frontPage()
			if s.web.front != id || front != file || t.state.Loading || t.state.Err != "" || s.web.local.watch == nil || s.web.local.mark != nil {
				return
			}
			s.web.pane.Shoot(id, 640, func(image []byte) {
				if len(image) == 0 {
					return
				}
				shot := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(image)
				s.call(func() {
					l := &s.web.local
					if l.shots[file] == shot {
						return
					}
					if l.shots == nil || len(l.shots) > 40 {
						l.shots = map[string]string{}
					}
					if l.revs == nil {
						l.revs = map[string]int{}
					}
					l.shots[file] = shot
					l.revs[file]++
					s.dirty = true
				})
			})
		})
	})
}

// MarkPage has the user mark the page in front, and returns what they marked
// as text for the prompt, with a picture of it attached; "" when they gave up.
func (v *Versta) MarkPage(ctx context.Context, session string) (string, error) {
	target, _ := v.attachmentTarget(session)
	if target == nil {
		return "", errNoSession
	}
	s := v.s
	m := &marking{done: make(chan pageMarks, 1)}
	var name string
	err := s.act(func() ([]proto.Command, error) {
		w := &s.web
		t := w.tabs[w.front]
		if w.pane == nil || t == nil || t.state.Err != "" || w.local.mark != nil {
			return nil, errNoRequest
		}
		name = t.url
		if file, ok := pageFile(t.url); ok {
			name = filepath.Base(file)
			if rel, ok := s.inSession(file); ok {
				name = rel
			}
		}
		m.tab = w.front
		w.local.mark = m
		w.pane.Mark(m.tab, true)
		return nil, nil
	})
	if err != nil {
		return "", err
	}
	select {
	case got := <-m.done:
		if len(got.shot) == 0 {
			return "", nil
		}
		var blind bool
		s.call(func() { blind = s.blind() })
		text := markText(name, got.notes, !blind)
		if blind {
			return text, nil // the picture would only keep the prompt from being sent
		}
		batch, err := addAttachment(nil, locales.MarkedPage()+".png", got.shot)
		if err != nil {
			return "", err
		}
		return text, v.commitAttachments(target, batch)
	case <-ctx.Done():
		s.call(func() { s.endMark(m) })
		return "", ctx.Err()
	}
}

// blind is the open session's model not seeing pictures.
func (s *Store) blind() bool {
	cur := s.c.Current
	return cur != nil && cur.Engine == "" && !s.modelSupportsImages(cur.Account, cur.Model)
}

// StopMarking gives up marking the page.
func (v *Versta) StopMarking() error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.endMark(v.s.web.local.mark)
		return nil, nil
	})
}

func (s *Store) endMark(m *marking) {
	if l := &s.web.local; m != nil && l.mark == m {
		l.mark = nil
		s.web.pane.Mark(m.tab, false)
		m.done <- pageMarks{}
		s.markEnded(m)
	}
}

// markEnded takes the picture of the page that marking it put off.
func (s *Store) markEnded(m *marking) {
	s.dirty = true
	if file, t := s.frontPage(); file != "" && s.web.front == m.tab && !t.state.Loading {
		s.pageLoaded(m.tab, file)
	}
}

// PageMarked tells what the user marked in a tab: notes as JSON, and a
// picture of the page with the marks on it; none when they gave up.
func (v *Versta) PageMarked(tab int, notes string, shot []byte) {
	v.s.call(func() {
		l := &v.s.web.local
		if l.mark == nil || l.mark.tab != tab {
			return
		}
		m := l.mark
		l.mark = nil
		m.done <- pageMarks{notes, shot}
		v.s.markEnded(m)
	})
}

// markText says what was marked, by the numbers in the picture. All of it is
// from the page, which can say anything: it is kept to short lines.
func markText(name, notes string, pictured bool) string {
	var marks []struct {
		Kind, Selector, Text, Note string
		W, H                       int
	}
	if json.Unmarshal([]byte(notes), &marks) != nil {
		marks = nil
	}
	head := locales.MarksOnly
	if pictured {
		head = locales.MarksOn
	}
	lines := []string{head(plainLine(name, 200))}
	for i, m := range marks[:min(len(marks), 40)] {
		var says []string
		if note := plainLine(m.Note, 500); note != "" {
			says = append(says, note)
		}
		if at := plainLine(m.Selector, 160); at != "" {
			if text := plainLine(m.Text, 80); text != "" {
				at += " " + strconv.Quote(text)
			}
			if m.W > 0 && m.H > 0 {
				at += " " + strconv.Itoa(m.W) + "×" + strconv.Itoa(m.H)
			}
			says = append(says, at)
		}
		lines = append(lines, strconv.Itoa(i+1)+". "+strings.Join(says, " — "))
	}
	return strings.Join(lines, "\n")
}

// plainLine is s on one line, of at most n characters.
func plainLine(s string, n int) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n]) + "…"
	}
	return s
}

// ClosePages ends serving pages, as the app quits.
func (s *Store) ClosePages() {
	s.web.local.closed.Store(true)
	s.web.local.server.Close()
	s.web.agents.Close()
}
