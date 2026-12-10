package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

type opener struct {
	label, icon, app string
}

var (
	candidateEditors = []opener{
		{"Cursor", "file-code", "Cursor"},
		{"VS Code", "brand-vscode", "Visual Studio Code"},
		{"VS Code Insiders", "brand-vscode", "Visual Studio Code - Insiders"},
		{"Zed", "file-code", "Zed"},
		{"Xcode", "file-code", "Xcode"},
		{"Sublime Text", "file-code", "Sublime Text"},
	}
	candidateTerminals = []opener{
		{"Terminal", "terminal-2", "Terminal"},
		{"Ghostty", "terminal-2", "Ghostty"},
		{"Warp", "terminal-2", "Warp"},
		{"iTerm2", "terminal-2", "iTerm"},
	}
	installedOnce sync.Once
	installedMap  map[string]bool
)

func detectInstalledApps() map[string]bool {
	installedOnce.Do(func() {
		installedMap = map[string]bool{}
		home, _ := os.UserHomeDir()
		roots := []string{"/Applications", "/System/Applications", "/System/Applications/Utilities"}
		if home != "" {
			roots = append(roots, filepath.Join(home, "Applications"))
		}
		check := func(appName string) bool {
			for _, r := range roots {
				if _, err := os.Stat(filepath.Join(r, appName+".app")); err == nil {
					return true
				}
			}
			return false
		}
		for _, o := range candidateEditors {
			installedMap[o.app] = check(o.app)
		}
		for _, o := range candidateTerminals {
			installedMap[o.app] = check(o.app)
		}
	})
	return installedMap
}

func (a *App) appInstalled(appName string) bool {
	if appName == "" {
		return true
	}
	if a.hasApp != nil {
		return a.hasApp(appName)
	}
	return detectInstalledApps()[appName]
}

// installedOpeners returns only the apps actually installed on this Mac,
// in order: editors, Finder, terminals.
func (a *App) installedOpeners() []opener {
	var out []opener
	for _, o := range candidateEditors {
		if a.appInstalled(o.app) {
			out = append(out, o)
		}
	}
	out = append(out, opener{locales.Finder(), "folder", ""})
	for _, o := range candidateTerminals {
		if a.appInstalled(o.app) {
			lbl := o.label
			if o.app == "Terminal" {
				lbl = locales.Terminal()
			}
			out = append(out, opener{lbl, o.icon, o.app})
		}
	}
	return out
}

func (a *App) preferredEditor() (label, appName string) {
	for _, o := range candidateEditors {
		if a.appInstalled(o.app) {
			return o.label, o.app
		}
	}
	return "", ""
}

func openIn(app, dir string) error {
	args := []string{dir}
	if app != "" {
		args = []string{"-a", app, dir}
	}
	out, err := exec.Command("open", args...).CombinedOutput()
	if err == nil {
		return nil
	}
	if app == "" {
		// No default app claims this file type (e.g. .go without an editor):
		// fall back to default text editor (-t), then Reveal in Finder (-R).
		if exec.Command("open", "-t", dir).Run() == nil {
			return nil
		}
		if exec.Command("open", "-R", dir).Run() == nil {
			return nil
		}
	}
	return fmt.Errorf("%s", strings.TrimSpace(string(out)))
}

func openBrowser(u string) error {
	if strings.TrimSpace(u) == "" {
		return nil
	}
	return exec.Command("open", u).Start()
}

func (a *App) barButton(key, symbol, label string, children func()) ui.Element {
	p := a.p
	b := ui.ButtonBase().Key(key).Style(style.Direction(style.Horizontal), style.Height(30), style.Padding(0, 12), style.Gap(6), style.Radius(12), style.Align(style.Center)).
		Label(label)
	m3Focus(b, p)
	m3State(b, p, p.SurfaceContainerHigh, false)
	b.Children(func() {
		sym(symbol, 15, p.OnSurfaceVariant)
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true))
		children()
	})
	return b
}

// workspaceCapsule renders a borderless M3 tonal AssistChip for switching workspace/branch or opening externally.
func (a *App) workspaceCapsule(cur *proto.Session) {
	p := a.p
	dir := cur.Cwd
	if cur.Repo != "" {
		dir = cur.Repo
	}
	label := filepath.Base(dir)
	if br := a.C.Workspace.Branch; br != "" {
		label += " · " + br
	}
	b := ui.ButtonBase().Key("workspace-capsule").Style(style.Direction(style.Horizontal), style.Height(30), style.Padding(0, 10), style.Gap(6), style.Radius(10), style.Align(style.Center), style.Shrink(1), style.MinWidth(0)).Label(label)
	m3Focus(b, p)
	base := style.Transparent
	if a.menu.openMenu {
		base = p.SurfaceContainerLow
	}
	m3State(b, p, base, false)
	b.Children(func() {
		sym("folder", 17, p.OnSurfaceVariant)
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		sym("chevron-down", 12, p.OnSurfaceVariant)
	})
	b.PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
		menuText := func(it *ui.MenuItem, text string) *ui.MenuItem {
			return it.Content(func(mc ui.MenuItemContent) {
				// TODO(mygo 1.0): .TextColor(mc.Text) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(text).Style(style.FontSize(13), style.TextColor(a.p.OnSurface), style.SingleLine(true))
			})
		}
		menuText(m.Submenu(locales.Project(), a.menuBuild(func(sm *ui.Menu) {
			seen := map[string]bool{}
			for _, s := range a.C.Sessions {
				dirPath := s.Cwd
				if s.Repo != "" {
					dirPath = s.Repo
				}
				if seen[dirPath] {
					continue
				}
				seen[dirPath] = true
				name := filepath.Base(dirPath)
				menuText(sm.Item(name).ID("proj:"+dirPath).Checked(dirPath == dir), name).OnClick(func() {
					defer a.touch()
					if dirPath != dir {
						if a.helloShown() {
							a.moveTo(dirPath)
						} else {
							a.do(a.C.NewSessionIn(dirPath))
						}
					}
				})
			}
			if a.pickDir != nil && a.update != nil {
				sm.Separator()
				menuText(sm.Item(locales.ChooseFolder()).ID("proj:choose"), locales.ChooseFolder()).OnClick(func() {
					defer a.touch()
					go func() {
						if chosen := a.pickDir(); chosen != "" {
							a.post(func() {
								if a.helloShown() {
									a.moveTo(chosen)
								} else {
									a.do(a.C.NewSessionIn(chosen))
								}
							})
						}
					}()
				})
			}
		})), locales.Project())
		if len(a.C.Workspace.Branches) > 0 && !cur.Worktree && a.C.CanAct() {
			menuText(m.Submenu(locales.Branch(), a.menuBuild(func(sm *ui.Menu) {
				for _, br := range a.C.Workspace.Branches {
					branch := br
					menuText(sm.Item(branch).ID("branch:"+branch).Checked(branch == a.C.Workspace.Branch), branch).OnClick(func() {
						defer a.touch()
						if branch != a.C.Workspace.Branch {
							a.do(a.C.Checkout(branch))
						}
					})
				}
			})), locales.Branch())
		}
		m.Separator()
		for _, o := range a.installedOpeners() {
			lbl := locales.OpenWith(o.label)
			menuText(m.Item(lbl).ID("open:"+o.label), lbl).OnClick(func() {
				defer a.touch()
				if err := a.openIn(o.app, cur.Cwd); err != nil {
					a.flash("alert-circle", locales.CouldntOpen(o.label, shortOpenErr(err)))
				}
			})
		}
	}), a.menuOptions(&a.menu.openMenu))
}

// commitField is the commit message; left empty, the session's title.
func (a *App) commitField() {
	p := a.p
	// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.commitMsg in a *ui.Signal and pass it
	// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
	a.textInput(&a.commitMsg).Placeholder(strings.TrimSpace(a.C.Current.Title)).Ref(&a.commitInput.el).Label(locales.CommitMessage()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Grow(1), style.MinWidth(0), style.Height(32), style.Radius(10), style.Background(p.SurfaceContainerHighest), style.Padding(0, 12))
}

func (a *App) commitGo() {
	msg := strings.TrimSpace(a.commitMsg)
	if msg == "" {
		msg = strings.TrimSpace(a.C.Current.Title)
	}
	b := a.button("commit-go", locales.Commit(), "", true).Label(locales.CommitChanges())
	b.Disabled(msg == "" || a.C.Workspace.Committing || a.C.Busy)
	// TODO(mygo 1.0): this handler changes a.commitMsg, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	b.OnClick(func() {
		defer a.touch()
		cmds, err := a.C.Commit(msg)
		if err == nil {
			a.commitMsg = ""
		}
		a.do(cmds, err)
	})
}

func (a *App) prTitle() string {
	if a.C.Current != nil {
		if t := strings.TrimSpace(a.C.Current.Title); t != "" {
			return t
		}
	}
	return a.C.Workspace.Branch
}

// prButton shows the branch's PR and CI status in the top bar, or offers to
// create a PR once changes are committed on a feature branch.
func (a *App) prButton() {
	w := a.C.Workspace
	p := a.p
	if w.PR != nil {
		icon := "brand-github"
		tip := w.PR.Title
		checkNote := ""
		switch w.PR.Checks {
		case "pass":
			icon, checkNote = "check", locales.ChecksPass()
		case "fail":
			icon, checkNote = "alert-circle", locales.ChecksFail()
		case "pending":
			icon, checkNote = "clock", locales.ChecksPending()
		}
		if checkNote != "" {
			if tip != "" {
				tip += " · " + checkNote
			} else {
				tip = checkNote
			}
		}
		b := a.barButton("pr-view", icon, locales.PrNumber(w.PR.Number), func() {})
		if tip != "" {
			b.Tooltip(tip)
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if a.clicked(b) && a.openURL != nil {
			if err := a.openURL(w.PR.URL); err != nil {
				a.err = err.Error()
			}
		}
		return
	}
	if w.Dirty || w.Ahead == 0 || w.Branch == "" || w.Branch == w.Base {
		return
	}
	_ = p
	b := a.barButton("pr-create", "git-compare", locales.CreatePr(), func() {})
	b.Disabled(w.Pushing || a.C.Busy)
	b.OnClick(func() {
		defer a.touch()
		a.do(a.C.CreatePR(a.prTitle(), ""))
	})
}
