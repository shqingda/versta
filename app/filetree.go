package app

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
)

type dirItem struct {
	name  string
	rel   string
	isDir bool
}

type treeNode struct {
	rel      string
	name     string
	isDir    bool
	expanded bool
	depth    int
}

const (
	maxTreeNodes   = 3000
	maxPreviewSize = 512 * 1024
)

func (a *App) ensureTreeCwd(cwd string) {
	if a.rv.treeCwd == cwd {
		return
	}
	a.rv.treeCwd = cwd
	a.rv.treeOpen = map[string]bool{}
	a.rv.treeCache = map[string][]dirItem{}
	a.rv.previewPath = ""
	a.rv.previewLines = nil
	a.rv.previewTok = nil
	a.rv.previewErr = ""
	a.rv.previewLoading = false
}

func (a *App) readDirCached(cwd, rel string) []dirItem {
	a.ensureTreeCwd(cwd)
	if items, ok := a.rv.treeCache[rel]; ok {
		return items
	}
	dir := cwd
	if rel != "" {
		dir = filepath.Join(cwd, rel)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		a.rv.treeCache[rel] = nil
		return nil
	}
	var items []dirItem
	for _, e := range entries {
		name := e.Name()
		if name == ".git" || name == ".DS_Store" || name == "node_modules" {
			continue
		}
		childRel := name
		if rel != "" {
			childRel = filepath.Join(rel, name)
		}
		items = append(items, dirItem{
			name:  name,
			rel:   childRel,
			isDir: e.IsDir(),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].isDir != items[j].isDir {
			return items[i].isDir
		}
		return strings.ToLower(items[i].name) < strings.ToLower(items[j].name)
	})
	a.rv.treeCache[rel] = items
	return items
}

func (a *App) buildTreeNodes(cwd string) []treeNode {
	a.ensureTreeCwd(cwd)
	var out []treeNode
	var walk func(rel string, depth int)
	walk = func(rel string, depth int) {
		for _, it := range a.readDirCached(cwd, rel) {
			if len(out) >= maxTreeNodes {
				return
			}
			exp := it.isDir && a.rv.treeOpen[it.rel]
			out = append(out, treeNode{
				rel:      it.rel,
				name:     it.name,
				isDir:    it.isDir,
				expanded: exp,
				depth:    depth,
			})
			if exp {
				walk(it.rel, depth+1)
			}
		}
	}
	walk("", 0)
	return out
}

func (a *App) gitStatusMap(cwd string) map[string]byte {
	out := map[string]byte{}
	for _, t := range a.C.Changes.Turns {
		for _, f := range t.Files {
			rel := f.Path
			if r, err := filepath.Rel(cwd, f.Path); err == nil && !strings.HasPrefix(r, "..") {
				rel = r
			}
			st := byte('M')
			if d := a.fileDiff(client.DiffKey(t.TurnSeq, f.Path)); d != nil && d.status != 0 {
				st = d.status
			}
			out[rel] = st
		}
	}
	return out
}

func (a *App) openFilePreview(cwd, rel string) {
	a.ensureTreeCwd(cwd)
	a.rv.previewPath = rel
	a.rv.previewRaw = false
	a.rv.previewLoading = true
	a.rv.previewErr = ""
	a.rv.previewLines = nil
	a.rv.previewTok = nil
	// TODO(mygo 1.0): ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
	a.rv.previewList = ListState{}

	load := func() (lines []string, toks [][]editor.Token, errMsg string) {
		abs := filepath.Join(cwd, rel)
		info, err := os.Stat(abs)
		if err != nil {
			return nil, nil, err.Error()
		}
		if info.IsDir() {
			return nil, nil, locales.EmptyDir()
		}
		if info.Size() > maxPreviewSize {
			return nil, nil, fmt.Sprintf("File too large to preview (%d KB)", info.Size()/1024)
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, nil, err.Error()
		}
		if bytes.IndexByte(data, 0) >= 0 {
			return nil, nil, "Binary file"
		}
		text := strings.ReplaceAll(string(data), "\r\n", "\n")
		lines = strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		toks = tokenize(rel, lines)
		return lines, toks, ""
	}

	if a.update == nil {
		lines, toks, errMsg := load()
		a.rv.previewLoading = false
		a.rv.previewLines = lines
		a.rv.previewTok = toks
		a.rv.previewErr = errMsg
		return
	}
	go func() {
		lines, toks, errMsg := load()
		a.post(func() {
			if a.rv.previewPath != rel {
				return
			}
			a.rv.previewLoading = false
			a.rv.previewLines = lines
			a.rv.previewTok = toks
			a.rv.previewErr = errMsg
		})
	}()
}

func (a *App) fileTreeList(cwd string) {
	nodes := a.buildTreeNodes(cwd)
	if len(nodes) == 0 {
		a.reviewNote(locales.NoFilesFound())
		return
	}
	a.fileTreeListNodes(cwd, nodes, 4)
}

func (a *App) fileTreeListNodes(cwd string, nodes []treeNode, topPad float32) {
	c := ui.Current()
	p := a.p
	status := a.gitStatusMap(cwd)
	st := &a.rv.treeList
	st.Key = func(i int) any { return nodes[i].rel }
	a.list(st, len(nodes), func(i int) {
		n := nodes[i]
		// TODO(mygo 1.0): .Padding(float32(8 + n.depth*14)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Padding(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		row := ui.ButtonBase().Key("ft:"+n.rel).Style(s.Direction(s.Horizontal), s.Height(28), s.Padding(0, 8, 0, float32(8+n.depth*14)), s.Gap(6), s.Radius(8), s.Align(s.Center), s.Justify(s.Start)).Label(n.name)
		m3Focus(row, p)
		m3State(row, p, s.Transparent, false)
		if n.isDir {
			row.Expanded(n.expanded)
		}
		abs := filepath.Join(cwd, n.rel)
		row.ContextMenu(a.menuBuild(func(m *ui.Menu) {
			if !n.isDir {
				m.Item(locales.Preview()).OnClick(func() {
					defer a.touch()
					a.openFilePreview(cwd, n.rel)
				})
				// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
				if a.openIn != nil {
					m.Item(locales.OpenInEditor()).OnClick(func() {
						defer a.touch()
						edLabel, edApp := a.preferredEditor()
						if err := a.openIn(edApp, abs); err != nil {
							if edLabel == "" {
								edLabel = n.name
							}
							a.flash("alert-circle", locales.CouldntOpen(edLabel, shortOpenErr(err)))
						}
					})
				}
			}
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if n.isDir {
				m.Item(locales.OpenInTerminal()).OnClick(func() {
					defer a.touch()
					a.openTerminalIn(abs)
				})
			}
			m.Item(locales.RevealInFinder()).OnClick(func() {
				defer a.touch()
				_ = exec.Command("open", "-R", abs).Start()
			})
			m.Item(locales.CopyPath()).OnClick(func() {
				defer a.touch()
				c.WriteClipboard(n.rel)
				a.flash("check", locales.CopyPath())
			})
		}))
		row.Children(func() {
			if n.isDir {
				disclosureChevron("ft:"+n.rel, n.expanded, 10, p.OnSurfaceVariant)
				sym("folder", 14, p.OnSurfaceVariant)
			} else {
				ui.Box().Style(s.Width(12), s.NoShrink(true))
				sym("file-text", 14, p.OnSurfaceVariant)
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(n.name).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
			if !n.isDir {
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if ch, ok := status[n.rel]; ok {
					col := p.OnSurfaceVariant
					if ch == 'A' {
						col = p.Plus
					} else if ch == 'D' {
						col = p.Minus
					}
					// TODO(mygo 1.0): .TextColor(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(string(ch)).Style(s.FontSize(11.5), s.FontWeight(600), s.TextColor(col), s.NoShrink(true))
				}
			}
		})
		// TODO(mygo 1.0): this handler changes a.rv.treeOpen[n.rel], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		row.OnClick(func() {
			defer a.touch()
			if n.isDir {
				a.rv.treeOpen[n.rel] = !n.expanded
			} else {
				a.openFilePreview(cwd, n.rel)
			}
		})
	}).Style(s.Grow(1), s.MinHeight(0), s.Padding(topPad, 8, 12, 8))
}

func (a *App) filePreviewView(cwd string, split bool) {
	c := ui.Current()
	p := a.p
	rel := a.rv.previewPath
	abs := filepath.Join(cwd, rel)
	lower := strings.ToLower(rel)
	isMD := strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown")
	const headerH = 40
	ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip)).Children(func() {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(s.Height(headerH), s.NoShrink(true), s.Padding(0, 10), s.Gap(6), s.Align(s.Center), s.Background(p.SurfaceContainerLow)).Children(func() {
			if !split {
				back := ui.ButtonBase().Key("fp-back").Style(s.Direction(s.Horizontal), s.Height(28), s.Padding(0, 8), s.Gap(4), s.Radius(8), s.Align(s.Center)).Label(locales.Close())
				m3Focus(back, p)
				m3State(back, p, s.Color{}, false)
				back.Children(func() {
					sym("arrow-back-up", 14, p.OnSurfaceVariant)
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(locales.Files()).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
				if a.clicked(back) {
					a.rv.previewPath = ""
					return
				}
			}
			crumb := strings.ReplaceAll(rel, string(filepath.Separator), "  ›  ")
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(crumb).Style(s.Font("monospace"), s.FontSize(12.5), s.TextColor(p.OnSurface), s.SingleLine(true), s.Grow(1), s.MinWidth(0)).TruncateMiddle()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if isMD {
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				seg := ui.Row().Key("fp-md-seg").Style(s.Height(28), s.Padding(2), s.Radius(14), s.Background(p.SurfaceContainerHigh), s.Gap(2), s.Align(s.Center), s.NoShrink(true))
				seg.Children(func() {
					opts := []struct {
						raw   bool
						label string
					}{{false, locales.Preview()}, {true, locales.Raw()}}
					for _, opt := range opts {
						on := a.rv.previewRaw == opt.raw
						btn := ui.ButtonBase().Key(fmt.Sprint("fp-md:", opt.raw)).Style(s.Direction(s.Horizontal), s.Height(24), s.Padding(0, 10), s.Gap(4), s.Radius(12), s.Align(s.Center)).Label(opt.label)
						m3Focus(btn, p)
						fg, weight := p.OnSurfaceVariant, 500
						if on {
							m3State(btn, p, p.SecondaryContainer, true)
							fg, weight = p.OnSecondaryContainer, 600
						} else {
							m3State(btn, p, s.Color{}, false)
						}
						btn.Children(func() {
							if on {
								sym("check", 12, fg)
							}
							// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(opt.label).Style(s.FontSize(11.5), s.FontWeight(s.Weight(weight)), s.TextColor(fg), s.SingleLine(true))
						})
						// TODO(mygo 1.0): this handler changes a.rv.previewRaw, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						btn.OnClick(func() {
							defer a.touch()
							a.rv.previewRaw = opt.raw
						})
					}
				})
			}
			a.iconPill("fp-copy", "copy", locales.CopyPath()).Style(s.Width(28), s.Height(28)).OnClick(func() {
				defer a.touch()
				c.WriteClipboard(rel)
				a.flash("check", locales.CopyPath())
			})
			a.iconPill("fp-finder", "folder", locales.RevealInFinder()).Style(s.Width(28), s.Height(28)).OnClick(func() {
				defer a.touch()
				_ = exec.Command("open", "-R", abs).Start()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.openIn != nil && a.clicked(a.iconPill("fp-open", "external-link", locales.OpenInEditor()).Style(s.Width(28), s.Height(28))) {
				edLabel, edApp := a.preferredEditor()
				if err := a.openIn(edApp, abs); err != nil {
					if edLabel == "" {
						edLabel = rel
					}
					a.flash("alert-circle", locales.CouldntOpen(edLabel, shortOpenErr(err)))
				}
			}
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if split && a.clicked(a.iconPill("fp-tree-toggle", "layout-sidebar-right", locales.ToggleWorkspaceTree()).Style(s.Width(28), s.Height(28))) {
				a.rv.treeHidden = !a.rv.treeHidden
			}
		})
		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch {
		case a.rv.previewLoading:
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(16, 0, 0, 0)).Children(func() {
				a.reviewNote(locales.Reading())
			})
		case a.rv.previewErr != "":
			ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
				emptyState(p, "file-text", a.rv.previewErr, "", nil)
			})
		case isMD && !a.rv.previewRaw:
			a.md.Theme = mdTheme(p, c.Theme())
			a.md.CodeBlock = a.codeBlock
			a.scrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(14, 18)).Children(func() {
				markdown.View(strings.Join(a.rv.previewLines, "\n"), &a.md)
			})
		default:
			st := &a.rv.previewList
			st.Key = func(i int) any { return i }
			a.list(st, len(a.rv.previewLines), func(i int) {
				line := a.rv.previewLines[i]
				var toks []editor.Token
				if i < len(a.rv.previewTok) {
					toks = a.rv.previewTok[i]
				}
				ui.Row().Style(s.Height(20), s.Padding(0, 10, 0, 0), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(strconv.Itoa(i+1)).Style(s.Width(40), s.NoShrink(true), s.Padding(0, 8, 0, 4), s.Font("monospace"), s.FontSize(11.5), s.FixedLineHeight(20), s.TextColor(p.OnSurfaceVariant), s.TextAlign(s.End))
					ui.Spans(a.codeSpans(strings.TrimRight(line, "\r\n"), toks)).
						Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0)).PreserveSpaces()
				})
			}).Style(s.Grow(1), s.MinHeight(0), s.Padding(6, 0, 12, 0))
		}
	})
}
