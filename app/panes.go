package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
)

// reviewTabs renders Material Design 3 Primary Tabs with an animated bottom Primary indicator.
func (a *App) reviewTabs(files int) {
	p := a.p
	tabs := []struct{ id, label string }{
		{"", locales.Changes()},
		{"files", locales.Files()},
		{"preview", locales.Browser()},
		{"term", locales.Terminal()},
	}
	if a.latestPlan() != nil || a.rv.tab == "plan" {
		tabs = append(tabs, struct{ id, label string }{"plan", locales.Plan()})
	}
	activeIdx := 0
	for i, t := range tabs {
		if a.rv.tab == t.id {
			activeIdx = i
			break
		}
	}
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(style.Height(barHeight), style.NoShrink(true), style.Padding(0, 10, 0, 12), style.Gap(6), style.Align(style.Center), style.BorderColor(p.OutlineVariant), style.BorderWidth(0, 0, 1, 0)).DragWindow().Children(func() {
		track := ui.Row().Key("rv-tabs").Style(style.Height(style.Fill), style.Align(style.Center))
		if a.rv.maximized {
			// TODO(mygo 1.0): .Shrink is an attribute now: put s.Shrink(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
			track.Style(style.Width(440)).Style(style.Shrink(1))
		} else {
			// TODO(mygo 1.0): .MinWidth is an attribute now: put s.MinWidth(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Grow is an attribute now: put s.Grow(…) in the element's Style, given a signal or a function of the state
			track.Style(style.Grow(1)).Style(style.MinWidth(0))
		}
		trackW := track.Bounds().W
		// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
		pos := a.animLiveEl("tab-pos", float32(activeIdx), animStandard, false)
		track.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if trackW > 8 {
				segW := trackW / float32(len(tabs))
				indW := min(float32(36), max(float32(18), segW*0.55))
				// TODO(mygo 1.0): .Left(pos*segW + (segW-indW)/2) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Size(indW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key("rv-ind").Style(style.Position(style.Absolute), style.Bottom(0), style.Left(func() float32 { return pos()*segW + (segW-indW)/2 }), style.Width(indW), style.Height(3), style.Background(p.Primary), style.ZIndex(2), style.Radius(3, 3, 0, 0)).PassThrough(true)
			}
			for _, t := range tabs {
				on := a.rv.tab == t.id
				b := ui.ButtonBase().Key("tab:"+t.label).Style(style.Direction(style.Horizontal), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Justify(style.Center), style.Height(32), style.Padding(0, 8), style.Gap(5), style.Radius(16), style.Align(style.Center), style.ZIndex(1)).Label(t.label)
				m3Focus(b, p)
				m3State(b, p, style.Transparent, false)
				fg, weight := p.OnSurfaceVariant, 500
				// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
				if on {
					fg, weight = p.Primary, 600
				}
				b.Group()
				b.Children(func() {
					// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(t.label).Style(style.FontSize(13.5), style.FontWeight(style.Weight(weight)), style.TextColor(fg), style.GroupHover(style.TextColor(p.OnSurface)), style.SingleLine(true))
					if t.id == "" && files > 0 {
						// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Height(18), style.Padding(0, 6), style.Radius(9), style.Background(p.SurfaceContainerHigh), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(fmt.Sprint(files)).Style(style.FontSize(11), style.FontWeight(600), style.TextColor(p.OnSurfaceVariant), style.FontFeatures("tnum"), style.SingleLine(true))
						})
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if trackW <= 8 && on {
						// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Box().Style(style.Position(style.Absolute), style.Bottom(0), style.Left(12), style.Right(12), style.Height(3), style.Background(p.Primary), style.Radius(3, 3, 0, 0))
					}
				})
				// TODO(mygo 1.0): this handler changes a.rv.tab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				b.OnClick(func() {
					defer a.touch()
					if t.id == "term" && a.rv.tab != "term" {
						a.showTerminal()
					} else {
						a.rv.tab = t.id
					}
				})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.rv.maximized {
			ui.Spacer()
		}
		tip := locales.MaximizePane()
		icon := "maximize-2"
		if a.rv.maximized {
			tip = locales.RestorePane()
			icon = "minimize-2"
		}
		// TODO(mygo 1.0): this handler changes a.rv.maximized, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.iconButtonSized("rv-maximize", icon, tip, 18).OnClick(func() {
			defer a.touch()
			a.rv.maximized = !a.rv.maximized
		})
		// TODO(mygo 1.0): this handler changes a.rv.open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.iconButtonSized("rv-close", "x", locales.HideChanges(), 18).OnClick(func() {
			defer a.touch()
			a.rv.open = false
			a.rv.maximized = false
		})
	})
}

type plan struct {
	Title string `json:"title"`
	Steps []struct {
		Step   string `json:"step"`
		Status string `json:"status"`
		Note   string `json:"note"`
	} `json:"steps"`
}

// latestPlan is the last plan the agent sent.
func (a *App) latestPlan() *plan {
	for i := len(a.C.Entries) - 1; i >= 0; i-- {
		e := a.C.Entries[i]
		if e.Role != client.Tool || e.Text != "update_plan" {
			continue
		}
		var pl plan
		if json.Unmarshal(e.Args, &pl) == nil && len(pl.Steps) > 0 {
			return &pl
		}
	}
	return nil
}

func (a *App) planPane() {
	p := a.p
	pl := a.latestPlan()
	if pl == nil {
		a.reviewNote(locales.NoPlanYet())
		return
	}
	done := 0
	for _, s := range pl.Steps {
		if s.Status == "done" {
			done++
		}
	}
	ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
		a.scrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(16, 18)).Children(func() {
			title := pl.Title
			if title == "" {
				title = locales.Plan()
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(style.FontSize(15), style.FontWeight(600), style.TextColor(p.OnSurface), style.Margin(0, 0, 4, 0))
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.PlanProgress(len(pl.Steps), done)).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Margin(0, 0, 14, 0))
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, s := range pl.Steps {
				ui.Row().Style(style.Gap(10), style.Padding(8, 0)).Children(func() {
					box := ui.Box().Style(style.Width(18), style.Height(18), style.Radius(6), style.NoShrink(true), style.Margin(1, 0, 0, 0), style.Align(style.Center), style.Justify(style.Center))
					fg := p.OnSurface
					switch s.Status {
					case "done":
						fg = p.OnSurfaceVariant
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						box.Style(style.Background(p.Primary)).Children(func() { sym("check", 12, p.OnPrimary) })
					case "in_progress":
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
						box.Style(style.Background(p.PrimaryContainer)).Style(style.BorderWidth(1.5), style.BorderColor(p.Primary)).Children(func() {
							// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(style.Width(6), style.Height(6), style.Radius(2), style.Background(p.Primary))
						})
					default:
						// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
						box.Style(style.BorderWidth(1.5), style.BorderColor(p.Outline))
					}
					ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
						// TODO(mygo 1.0): .TextColor(fg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(s.Step).Style(style.FontSize(14), style.LineHeight(1.45), style.TextColor(fg))
						if s.Note != "" {
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(s.Note).Style(style.FontSize(13), style.LineHeight(1.45), style.TextColor(p.OnSurfaceVariant))
						}
					})
				})
			}
		})
	})
}

// filesPane shows a collapsible workspace directory tree with in-pane file preview,
// and falls back to fuzzy search when a query is entered. When wide or maximized,
// it shows the code preview and workspace tree side-by-side.
func (a *App) filesPane() {
	c := ui.Current()
	p := a.p
	cur := a.C.Current
	if cur == nil {
		a.reviewNote(locales.NoOpenSession())
		return
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.pierre.wv != nil {
		a.syncPierre("files", nil)
		ui.WebView(a.pierre.wv).Style(style.Grow(1))
		return
	}
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	w := c.Size().Get().Width
	split := (a.rv.maximized || a.reviewWidth() >= 560) && w >= 640
	if !split && a.rv.previewPath != "" {
		a.filePreviewView(cur.Cwd, false)
		return
	}
	renderTree := func() {
		q := strings.TrimSpace(a.rv.fileQuery)
		ui.Column().Style(style.Grow(1), style.MinHeight(0), style.Overflow(style.Clip)).Children(func() {
			ui.Column().Style(style.NoShrink(true), style.Padding(10, 12, 8, 12)).Children(func() {
				// TODO(mygo 1.0): ui.SearchField takes a signal in 1.0, not a pointer: keep a.rv.fileQuery in a *ui.Signal and pass it
				ui.SearchField(a.strSig(&a.rv.fileQuery)).OnChange(a.touchText).Placeholder(locales.FilterFiles()).Label(locales.Search())
			})
			rendered := false
			if q == "" {
				if nodes := a.buildTreeNodes(cur.Cwd); len(nodes) > 0 {
					a.fileTreeListNodes(cur.Cwd, nodes, 6)
					rendered = true
				}
			}
			if !rendered {
				if key := cur.Cwd + "\x00" + q; a.filesKey != key && a.C.Phase == client.Ready {
					if cmds := a.C.FindFiles(q); cmds != nil {
						a.filesKey = key
						a.quiet(cmds, nil)
					}
				}
				if len(a.C.Files) == 0 {
					ui.Column().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
						a.reviewNote(locales.NoFilesFound())
					})
				} else {
					a.scrollView().Style(style.Grow(1), style.MinHeight(0), style.Padding(8, 8, 12, 8)).Children(func() {
						for _, f := range a.C.Files {
							isDir := strings.HasSuffix(f, "/")
							icon := "file-text"
							if isDir {
								icon = "folder"
							}
							row := ui.ButtonBase().Key("rf:"+f).Style(style.Direction(style.Horizontal), style.Height(32), style.Padding(0, 10), style.Gap(8), style.Radius(8), style.Align(style.Center), style.Justify(style.Start)).Label(f)
							m3Focus(row, p)
							m3State(row, p, style.Transparent, false)
							file := f
							row.ContextMenu(a.menuBuild(func(m *ui.Menu) {
								// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
								if !isDir {
									m.Item(locales.Preview()).OnClick(func() {
										defer a.touch()
										a.openFilePreview(cur.Cwd, file)
									})
								}
								// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
								if isDir {
									m.Item(locales.OpenInTerminal()).OnClick(func() {
										defer a.touch()
										a.openTerminalIn(filepath.Join(cur.Cwd, file))
									})
								}
								if !isDir && a.openIn != nil {
									m.Item(locales.OpenInEditor()).OnClick(func() {
										defer a.touch()
										edLabel, edApp := a.preferredEditor()
										if err := a.openIn(edApp, filepath.Join(cur.Cwd, file)); err != nil {
											if edLabel == "" {
												edLabel = file
											}
											a.flash("alert-circle", locales.CouldntOpen(edLabel, shortOpenErr(err)))
										}
									})
								}
								m.Item(locales.CopyPath()).OnClick(func() {
									defer a.touch()
									c.WriteClipboard(file)
									a.flash("check", locales.CopyPath())
								})
							}))
							row.Children(func() {
								sym(icon, 15, p.OnSurfaceVariant)
								// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(f).Style(style.Font("monospace"), style.FontSize(13), style.TextColor(p.OnSurface), style.SingleLine(true), style.MinWidth(0)).TruncateMiddle()
							})
							// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
							if a.clicked(row) && !isDir {
								abs := filepath.Join(cur.Cwd, f)
								if _, err := os.Stat(abs); err == nil {
									a.openFilePreview(cur.Cwd, f)
								} else if a.openIn != nil {
									edLabel, edApp := a.preferredEditor()
									if err := a.openIn(edApp, abs); err != nil {
										if edLabel == "" {
											edLabel = f
										}
										a.flash("alert-circle", locales.CouldntOpen(edLabel, shortOpenErr(err)))
									}
								}
							}
						}
					})
				}
			}
		})
	}
	if !split {
		renderTree()
		return
	}
	ui.Row().Style(style.Grow(1), style.MinHeight(0), style.Align(style.Stretch)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.rv.previewPath != "" {
				a.filePreviewView(cur.Cwd, true)
			} else {
				ui.Row().Style(style.Height(38), style.NoShrink(true), style.Padding(0, 10), style.Align(style.Center)).Children(func() {
					ui.Spacer()
					// TODO(mygo 1.0): this handler changes a.rv.treeHidden, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.iconPill("fp-tree-toggle", "layout-sidebar-right", locales.ToggleWorkspaceTree()).Style(style.Width(28), style.Height(28)).OnClick(func() {
						defer a.touch()
						a.rv.treeHidden = !a.rv.treeHidden
					})
				})
				emptyState(p, "file-text", locales.SelectFileToPreview(), "", nil)
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if !a.rv.treeHidden {
			// TODO(mygo 1.0): .BorderColor(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Column().Style(style.Width(244), style.NoShrink(true), style.BorderColor(p.OutlineVariant), style.BorderWidth(0, 0, 0, 1)).Children(func() {
				renderTree()
			})
		}
	})
}
