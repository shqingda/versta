package app

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

type hero struct {
	session string
	placed  bool
	empty   map[string]bool
	sheet   ui.Rect
	words   ui.Rect
}

const (
	heroWait    = 250 * time.Millisecond
	heroLine    = .4
	heroRefH    = 112
	heroWordsAt = 16
	overviewMax = 3
)

func (a *App) overview() (known, empty bool) {
	cur := a.C.Current
	if cur == nil {
		return false, false
	}
	w := a.C.Workspace
	if w.Read > 0 {
		empty = len(w.Files) == 0 && len(w.Commits) == 0 && len(w.Recent) == 0
		if a.hero.empty == nil {
			a.hero.empty = map[string]bool{}
		}
		a.hero.empty[cur.Cwd] = empty
		return true, empty
	}
	empty, known = a.hero.empty[cur.Cwd]
	return known, empty
}

func (a *App) heroed() bool {
	known, empty := a.overview()
	return a.helloShown() && known && empty
}

func (a *App) placeHero(dock ui.Element) {
	c := ui.Current()
	_ = c.Root()
	target := float32(0)
	if a.heroed() {
		target = 1
	}
	known, _ := a.overview()
	if id := a.C.Current.ID; a.hero.session != id {
		a.hero.session = id
		a.hero.placed = !a.helloShown() || known
		// TODO(mygo 1.0): animations keyed on an element are gone: Jump, Velocity and Settled are methods of the *ui.Animated made once (see docs/ui/migration.md#animation)
		a.jump("hero", target)
		fade := float32(0)
		if a.hero.placed {
			fade = 1
		}
		a.jump("hero-fade", fade)
	} else if !a.hero.placed && known {
		a.hero.placed = true
		a.jump("hero", target)
		a.jump("hero-fade", 0)
	}
	fade := ui.Animation{Duration: 180 * time.Millisecond, Ease: easeEmphasizedDecelerate, NonMotion: true}
	if !a.hero.placed {
		fade.Delay = heroWait
	}
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	op := a.animTo("hero-fade", 1, fade)
	if op > 0 {
		a.hero.placed = true
	}
	t := a.animTo("hero", target, animEnter)
	if t > .001 {
		words, sheet := a.hero.words, a.hero.sheet
		if sheet.H > 0 && words.H > 0 {
			top := sheet.Y + (sheet.H-heroRefH)*heroLine + heroWordsAt
			if dy := words.Y - top; dy > 0 {
				// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
				dock.Style(s.Translate(0, -dy*t))
			}
		}
	}
	if op < .999 {
		// TODO(mygo 1.0): .Opacity is an attribute now: put s.Opacity(…) in the element's Style, given a signal or a function of the state
		dock.Style(ui.LiveOpacity(op))
	}
}

// hello renders an expressive Material You × FlClash Bento workspace dashboard.
func (a *App) hello() {
	if known, empty := a.overview(); !known || empty {
		return
	}
	p := a.p
	cur := a.C.Current
	w := a.C.Workspace
	recent := a.recentNotListed()
	commitsCard := func() {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Radius(18), s.Background(p.SurfaceContainerLow), s.Padding(14, 16), s.Gap(4)).Children(func() {
			a.overviewSection(locales.RecentCommits())
			for _, cm := range w.Commits {
				a.overviewRow("ov-commit:"+cm.Hash, "git-commit", cm.Subject, ago(a.now(), time.Unix(cm.Time, 0)), false)
			}
		})
	}
	recentCard := func() {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.Width(s.Fill), s.Radius(18), s.Background(p.SurfaceContainerLow), s.Padding(14, 16), s.Gap(4)).Children(func() {
			a.overviewSection(locales.RecentFiles())
			for _, f := range recent {
				rel := a.relPath(cur.Cwd, f.Path)
				// TODO(mygo 1.0): this handler changes a.rv.open, a.rv.tab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				a.overviewRow("ov-file:"+f.Path, "file", rel, ago(a.now(), time.Unix(f.Time, 0)), true).OnClick(func() {
					defer a.touch()
					a.rv.open, a.rv.tab = true, "files"
					a.openFilePreview(cur.Cwd, rel)
				})
			}
		})
	}

	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	ui.Column().Key("overview").Style(a.enter(ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}, s.Opacity(0)), s.Width(720), s.MaxWidth(s.Percent(100)), s.Gap(12)).
		Children(func() {
			// Unboxed Typographic Workspace Header
			ui.Column().Style(s.Padding(2, 4, 4, 4), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Align(s.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(filepath.Base(cur.Cwd)).Style(s.FontSize(20), s.FontWeight(700), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if w.Branch != "" {
							ui.Row().Style(s.Gap(4), s.Align(s.Center), s.NoShrink(true)).Children(func() {
								sym("git-branch", 12, p.OnSurfaceVariant)
								// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
								ui.Text(w.Branch).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
							})
						}
					})
					// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					switch {
					case len(w.Files) > 0:
						ui.Row().Style(s.Height(24), s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							// TODO(mygo 1.0): .Background(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(p.Primary))
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(locales.UncommittedCount(len(w.Files))).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.FontFeatures("tnum"))
						})
					case w.Branch != "":
						ui.Row().Style(s.Height(24), s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
							sym("check", 12, p.OnSurfaceVariant)
							// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
							ui.Text(locales.NoUncommitted()).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
						})
					}
				})
			})

			// 2-Column Bento Grid
			// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			switch {
			case len(w.Files) > 0:
				ui.Row().Style(s.Gap(12), s.Align(s.Stretch)).Children(func() {
					// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Radius(18), s.Background(p.SurfaceContainerLow), s.Padding(14, 16), s.Gap(4)).Children(func() {
						a.overviewSection(locales.Changes())
						for i, f := range w.Files {
							if i == overviewMax {
								break
							}
							meta := lineCounts(f.Added, f.Removed)
							a.overviewRow("ov-diff:"+f.Path, "file-pencil", a.relPath(cur.Cwd, f.Path), meta, true).OnClick(func() {
								defer a.touch()
								a.showUncommitted(f.Path)
							})
						}
					})
					if len(w.Commits) > 0 || len(recent) > 0 {
						ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(12)).Children(func() {
							if len(w.Commits) > 0 {
								commitsCard()
							}
							if len(recent) > 0 {
								recentCard()
							}
						})
					}
				})
			case len(w.Commits) > 0 && len(recent) > 0:
				ui.Row().Style(s.Gap(12), s.Align(s.Stretch)).Children(func() {
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() { commitsCard() })
					ui.Column().Style(s.Grow(1), s.Basis(0), s.MinWidth(0)).Children(func() { recentCard() })
				})
			default:
				if len(w.Commits) > 0 {
					commitsCard()
				}
				if len(recent) > 0 {
					recentCard()
				}
			}
		})
}

func (a *App) recentNotListed() []proto.RecentFile {
	w := a.C.Workspace
	listed := map[string]bool{}
	for i, f := range w.Files {
		if i == overviewMax {
			break
		}
		listed[f.Path] = true
	}
	var out []proto.RecentFile
	for _, f := range w.Recent {
		if !listed[f.Path] {
			out = append(out, f)
		}
	}
	return out
}

func (a *App) overviewSection(label string) {
	// TODO(mygo 1.0): .TextColor(a.p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Text(label).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(a.p.OnSurfaceVariant), s.Margin(2, 0, 6, 4), s.SingleLine(true))
}

func (a *App) overviewRow(key, icon, text, meta string, opens bool) ui.Element {
	p := a.p
	var row ui.Element
	if opens {
		row = ui.ButtonBase().Key(key).Style(s.Direction(s.Horizontal)).Label(text)
		m3Focus(row, p)
		m3State(row, p, s.Transparent, false)
	} else {
		row = ui.Row().Key(key)
	}
	// TODO(mygo 1.0): .AlignItems is an attribute now: put s.Align(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Gap is an attribute now: put s.Gap(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Padding is an attribute now: put s.Padding(…) in the element's Style, given a signal or a function of the state
	// TODO(mygo 1.0): .Height is an attribute now: put s.Height(…) in the element's Style, given a signal or a function of the state
	row.Style(s.Height(32)).Style(s.Padding(0, 8)).Style(s.Gap(8)).Style(s.Radius(10)).Style(s.Align(s.Center))
	row.Children(func() {
		sym(icon, 15, p.OnSurfaceVariant)
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(text).Style(s.FontSize(13.5), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		ui.Spacer()
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(meta).Style(s.FontSize(12), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.NoShrink(true), s.FontFeatures("tnum"))
	})
	return row
}

func (a *App) showUncommitted(path string) {
	a.rv.open, a.rv.tab, a.rv.uncommitted, a.rv.branch, a.rv.turn = true, "", true, false, 0
	key := client.DiffKey(0, path)
	a.rv.sel, a.rv.jump = key, key
}

func (a *App) relPath(cwd, path string) string {
	if rel, err := filepath.Rel(cwd, path); err == nil && !filepath.IsAbs(rel) && rel != ".." && !hasDotDot(rel) {
		return rel
	}
	return path
}

func hasDotDot(rel string) bool {
	return len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator)
}

func lineCounts(added, removed int) string {
	var parts []string
	if added > 0 || removed == 0 {
		parts = append(parts, "+"+strconv.Itoa(added))
	}
	if removed > 0 {
		parts = append(parts, "−"+strconv.Itoa(removed))
	}
	return strings.Join(parts, " ")
}
