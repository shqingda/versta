package app

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

// slash is the / menu over the composer: the app's own commands and the
// folder's skills, for a draft that is a / word and nothing more.
type slash struct {
	sel       int
	open      bool
	shut      string // the draft Escape put the menu away for
	scrollSel bool   // scroll selected row into view once after ↑/↓
}

type slashItem struct {
	name, icon, note string
	run              func()
}

// slashQuery is the word after the /, if the draft is only that.
func (a *App) slashQuery() (string, bool) {
	q, ok := strings.CutPrefix(a.draft, "/")
	if !ok || strings.IndexFunc(q, unicode.IsSpace) >= 0 {
		return "", false
	}
	return strings.ToLower(q), true
}

func (a *App) slashItems() []slashItem {
	q, ok := a.slashQuery()
	if !ok || a.C.Current == nil {
		return nil
	}
	clear := func() { a.draft = "" }
	all := []slashItem{
		{"new", "edit", locales.NewSession(), func() { clear(); a.do(a.C.NewSession()) }},
		{"init", "file-text", locales.InitNote(), func() { a.draft, a.toEnd = locales.InitPrompt(), true }},
		{"review", "git-branch", locales.ReviewNote(), func() {
			a.rv.open = true
			a.draft, a.toEnd = locales.ReviewPrompt(), true
		}},
		{"changes", "layout-sidebar-right", locales.ShowChanges(), func() { clear(); a.rv.open = !a.rv.open }},
		{"find", "search", locales.FindInSession(), func() { clear(); a.openFind() }},
		{"search", "search", locales.Search(), func() { clear(); a.openPalette() }},
		{"settings", "adjustments-horizontal", locales.Settings(), func() { clear(); a.openSettings() }},
		{"skills", "puzzle", locales.SettingsMcp(), func() { clear(); a.openMCP() }},
	}
	// The composer's own menus, opened from here.
	all = append(all,
		slashItem{"model", "sparkles", locales.DefaultModel(), func() { clear(); a.menu.modelMenu = true }},
		slashItem{"effort", "brain", locales.ReasoningEffort(), func() { clear(); a.menu.modelMenu = true }},
	)
	// /undo puts back the last turn's changes not yet undone.
	if turns := a.C.Changes.Turns; !a.C.Busy {
		for i := len(turns) - 1; i >= 0; i-- {
			if t := turns[i]; len(t.Files) > 0 && !a.C.Changes.Reverted[t.TurnSeq] {
				seq := t.TurnSeq
				all = append(all, slashItem{"undo", "arrow-back-up", locales.UndoAll() + " · " + locales.ChangedFiles(len(t.Files)), func() {
					clear()
					a.do(a.C.Revert(seq, "", false))
				}})
				break
			}
		}
	}
	if !a.C.Busy && len(a.rewindPrompts()) > 0 {
		all = append(all, slashItem{"rewind", "history", locales.Rewind(), func() {
			clear()
			a.openRewind()
		}})
	}
	if !a.C.Busy && (a.C.Workspace.Branch != "" || a.C.Current.Worktree) {
		wt := !a.C.Current.Worktree
		note := locales.WorktreeSub()
		if len(a.C.Entries) > 0 {
			note = locales.HandoffToWorktree()
			if !wt {
				note = locales.HandoffToLocal()
			}
		} else if !wt {
			note = locales.LocalSub()
		}
		all = append(all, slashItem{"worktree", "git-branch", note, func() {
			clear()
			a.do(a.C.Update(proto.SessionUpdate{Worktree: &wt}))
		}})
	}
	if !a.C.Busy && len(a.C.Entries) > 0 {
		all = append(all,
			slashItem{"compact", "fold", locales.CompactNow(), func() { clear(); a.do(a.C.Compact()) }},
			slashItem{"fork", "git-branch", locales.ForkNote(), func() {
				clear()
				a.do(a.C.Fork(a.C.Current.ID))
				a.flash("git-branch", locales.ForkSession())
			}},
		)
	}
	if len(a.C.Entries) > 0 {
		all = append(all,
			slashItem{"retitle", "sparkles", locales.RegenerateTitleNote(), func() {
				clear()
				a.do(a.C.Retitle(a.C.Current.ID))
			}},
			slashItem{"export", "copy", locales.ExportNote(), func() {
				c := ui.Current()
				clear()
				c.WriteClipboard(a.sessionMarkdown())
				a.flash("check", locales.ExportMarkdown())
			}},
		)
	}
	all = append(all, slashItem{"btw", "message", locales.SideAskNote(), func() {
		clear()
		a.openSideAsk()
	}})
	if a.C.Busy {
		all = append(all, slashItem{"stop", "player-stop", locales.Stop(), func() { clear(); a.do(a.C.Cancel()) }})
	}
	for _, m := range modeRows() {
		mode := m.id
		all = append(all, slashItem{mode, m.icon, m.label + " · " + m.sub, func() {
			clear()
			a.do(a.C.Update(proto.SessionUpdate{Mode: &mode}))
		}})
	}
	if l := a.C.MCP; l != nil && a.C.MCPFor == a.C.Current.Cwd {
		for _, sk := range l.Skills {
			if sk.Disabled {
				continue
			}
			name := sk.Name
			all = append(all, slashItem{name, "sparkles", sk.Description, func() {
				// Keep the clean /skill-name token in the composer like Claude.
				a.draft, a.toEnd = "/"+name+" ", true
			}})
		}
		for _, cmd := range l.Commands {
			name := cmd.Name
			all = append(all, slashItem{name, "file-text", cmd.Description, func() {
				// What follows the name goes where $ARGUMENTS is, on send.
				a.draft, a.toEnd = "/"+name+" ", true
			}})
		}
		for _, pr := range l.Prompts {
			name := pr.Server + ":" + pr.Name
			desc := pr.Description
			if desc == "" && len(pr.Arguments) > 0 {
				var args []string
				for _, arg := range pr.Arguments {
					args = append(args, "<"+arg+">")
				}
				desc = strings.Join(args, " ")
			}
			all = append(all, slashItem{name, "plug", desc, func() {
				a.draft, a.toEnd = "/"+name+" ", true
			}})
		}
	} else if a.slashAsked != a.C.Current.Cwd && a.C.Phase == client.Ready {
		a.slashAsked = a.C.Current.Cwd // once a folder, not every frame
		a.quiet(a.C.ReadMCP())
	}
	var out []slashItem
	for _, it := range all {
		if strings.HasPrefix(strings.ToLower(it.name), q) {
			out = append(out, it)
		}
	}
	return out
}

// slashMenu shows the / menu over the composer.
// slashName is the column the names take, so the notes line up.
const slashName = 140

func (a *App) slashMenu() {
	s := &a.slash
	s.open = false
	if s.shut != "" && s.shut == a.draft {
		return
	}
	s.shut = ""
	items := a.slashItems()
	if len(items) == 0 {
		return
	}
	s.sel = min(s.sel, len(items)-1)
	s.open = true
	p := a.p
	list := ui.Column().Key("slash-menu").Style(a.enter(animFast, style.Opacity(0), style.Y(6), style.Scale(.985)), style.Margin(0, 8, 8, 8), style.Padding(6), style.Radius(16), style.Background(p.SurfaceContainerHigh))
	elevation2(list, p)
	list.Children(func() {
		a.scrollView().Style(style.MaxHeight(320)).Children(func() {
			for i, it := range items {
				row := ui.ButtonBase().Key("slash:"+it.name).Style(style.Direction(style.Horizontal), style.Height(34), style.Padding(0, 10), style.Gap(12), style.Radius(10), style.Align(style.Center), style.Justify(style.Start)).Label("/" + it.name).KeepFocus()
				m3Focus(row, p)
				fg, sub := p.OnSurface, p.OnSurfaceVariant
				if i == s.sel {
					row.Style(style.Background(p.SecondaryContainer))
					fg = p.OnSecondaryContainer
					if s.scrollSel {
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
						s.scrollSel = false
					}
				} else {
					m3State(row, p, style.Color{}, false)
				}
				row.Children(func() {
					ui.Text("/"+it.name).Style(style.Font("monospace"), style.FontSize(13), style.TextColor(fg), style.SingleLine(true), style.Ellipsis("…"), style.Width(slashName), style.NoShrink(true))
					ui.Text(it.note).Style(style.FontSize(12.5), style.TextColor(sub), style.SingleLine(true), style.MinWidth(0))
				})
				row.OnClick(func() {
					defer a.touch()
					it.run()
					s.sel = 0
				})
			}
		})
	})
	a.slashRun = func(i int) { items[i].run() }
	a.slashLen = len(items)
}

// slashKey moves through the / menu and runs from it.
func (a *App) slashKey(k ui.TextKey) bool {
	s := &a.slash
	n := a.slashLen
	if !s.open || n == 0 || k.Mods != 0 {
		return false
	}
	switch k.Key {
	case ui.KeyUp:
		s.sel = (s.sel + n - 1) % n
		s.scrollSel = true
	case ui.KeyDown:
		s.sel = (s.sel + 1) % n
		s.scrollSel = true
	case ui.KeyEnter, ui.KeyTab:
		a.slashRun(min(s.sel, n-1))
		s.sel = 0
		k.SetText(a.draft)
	case ui.KeyEscape:
		s.shut = a.draft
	default:
		return false
	}
	return true
}

// expandCommand turns "/name words" into the saved command's prompt, the
// words in place of $ARGUMENTS, or after it if it has no such place.
func (a *App) expandCommand(text string) string {
	l := a.C.MCP
	rest, ok := strings.CutPrefix(text, "/")
	if !ok || l == nil {
		return text
	}
	name, args, _ := strings.Cut(rest, " ")
	for _, cmd := range l.Commands {
		if cmd.Name != name {
			continue
		}
		args = strings.TrimSpace(args)
		if strings.Contains(cmd.Body, "$ARGUMENTS") {
			return strings.ReplaceAll(cmd.Body, "$ARGUMENTS", args)
		}
		if args != "" {
			return cmd.Body + "\n\n" + args
		}
		return cmd.Body
	}
	return text
}
