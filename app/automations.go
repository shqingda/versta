package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

type automationsState struct {
	formOpen     bool
	editID       string
	name         string
	schedule     string
	prompt       string
	cwd          string
	deletingID   string
	deletingName string
}

func (a *App) openAutomations() {
	a.automationsOpen = true
	a.settingsOpen = false
	a.navPage = "automations"
	a.quiet(a.C.ReadAutomations())
}

func (a *App) automationsView() {
	p := a.p
	st := &a.automationsUI
	if st.cwd == "" {
		st.cwd = a.C.Cwd
		if a.C.Current != nil && a.C.Current.Cwd != "" {
			st.cwd = a.C.Current.Cwd
		}
	}
	if st.schedule == "" {
		st.schedule = "@daily"
	}

	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(p.Surface), s.Overflow(s.Clip)).Children(func() {
		ui.Row().Style(s.Height(barHeight), s.NoShrink(true), s.Padding(0, 20), s.Gap(10), s.Align(s.Center)).
			DragWindow().Children(func() {
			sym("clock-play", 18, p.Primary)
			ui.Text(locales.Automations()).Style(s.FontSize(17), s.FontWeight(600), s.LetterSpacing(-.2), s.TextColor(p.OnSurface), s.SingleLine(true))
			ui.Spacer()
			a.button("auto-new-top", locales.NewAutomation(), "plus", true).OnClick(func() {
				defer a.touch()
				st.formOpen = !st.formOpen
				st.editID = ""
				st.name, st.prompt = "", ""
				st.schedule = "@daily"
			})
			done := ui.ButtonBase().Key("auto-close").Style(s.Direction(s.Horizontal), s.NoShrink(true), s.Width(32), s.Height(32), s.Margin(0, 0, 0, 4), s.Radius(16), s.Align(s.Center), s.Justify(s.Center)).
				Label(locales.Close()).Tooltip(locales.Close()).KeyShortcuts(0, ui.KeyEscape)
			m3Focus(done, p)
			m3State(done, p, s.Color{}, false)
			done.Children(func() { sym("x", 16, p.OnSurfaceVariant) })
			done.OnClick(func() {
				defer a.touch()
				a.automationsOpen = false
				a.navPage = "sessions"
			})
		})
		a.scrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(680), s.MaxWidth(s.Percent(100)), s.AlignSelf(s.Center), s.Padding(20, 28, 52, 28), s.Gap(14)).Children(func() {
				ui.Text(locales.AutomationsLede()).Style(s.FontSize(13.5), s.LineHeight(1.5), s.TextColor(p.OnSurfaceVariant), s.Margin(0, 0, 4, 0))
				if st.formOpen {
					a.automationForm()
				}
				list := a.C.Automations
				switch {
				case list == nil:
					ui.Text(locales.Reading()).Style(s.FontSize(13), s.TextColor(p.OnSurfaceVariant))
				case len(list.Items) == 0:
					group(p, func() {
						emptyState(p, "clock-play", locales.Automations(), locales.AutomationsEmpty(), func() {
							a.button("auto-empty-add", locales.NewAutomation(), "plus", true).OnClick(func() {
								defer a.touch()
								st.formOpen = true
								st.editID = ""
							})
						})
					})
				default:
					group(p, func() {
						for i, it := range list.Items {
							if i > 0 {
								ui.Box().Key(fmt.Sprint("auto-sep:", i)).Style(s.Height(1), s.NoShrink(true), s.Background(p.OutlineVariant))
							}
							a.automationRow(it)
						}
					})
				}
			})
		})
	})
	a.automationDeleteDialog()
}

func (a *App) automationForm() {
	p := a.p
	st := &a.automationsUI
	group(p, func() {
		ui.Column().Style(s.Padding(16), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.name in a *ui.Signal and pass it
				a.textInput(&st.name).
					Placeholder(locales.AutomationName()).Key("auto-name").
					Label(locales.AutomationName()).Style(s.PlaceholderColor(p.OnSurfaceVariant), s.FontSize(13), s.TextColor(p.OnSurface), s.SingleLine(true), s.Height(34), s.Padding(0, 12), s.Radius(10), s.Background(p.SurfaceContainerHighest), s.Grow(1), s.MinWidth(0))
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.schedule in a *ui.Signal and pass it
				a.textInput(&st.schedule).
					Placeholder("@daily").Key("auto-sched").
					Label(locales.AutomationSchedule()).Style(s.PlaceholderColor(p.OnSurfaceVariant), s.Font("monospace"), s.FontSize(12.5), s.TextColor(p.OnSurface), s.SingleLine(true), s.Height(34), s.Padding(0, 12), s.Radius(10), s.Background(p.SurfaceContainerHighest), s.Width(176))
			})
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.cwd in a *ui.Signal and pass it
			a.textInput(&st.cwd).
				Placeholder(locales.ChooseFolder()).Key("auto-cwd").
				Label(locales.ChooseFolder()).Style(s.PlaceholderColor(p.OnSurfaceVariant), s.Font("monospace"), s.FontSize(12), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.Height(32), s.Padding(0, 12), s.Radius(10), s.Background(p.SurfaceContainerHighest))
			// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.prompt in a *ui.Signal and pass it
			a.textInput(&st.prompt).
				Placeholder(locales.AutomationPrompt()).Key("auto-prompt").
				Label(locales.AutomationPrompt()).Style(s.PlaceholderColor(p.OnSurfaceVariant), s.FontSize(13), s.TextColor(p.OnSurface), s.Height(72), s.Padding(10, 12), s.Radius(10), s.Background(p.SurfaceContainerHighest))
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				for _, preset := range []string{"@hourly", "@daily", "0 9 * * 1-5"} {
					a.pushButton("auto-pre:"+preset, preset).OnClick(func() {
						defer a.touch()
						st.schedule = preset
					})
				}
				ui.Spacer()
				a.button("auto-cancel", locales.Cancel(), "", false).OnClick(func() {
					defer a.touch()
					st.formOpen = false
				})
				canSave := strings.TrimSpace(st.name) != "" && strings.TrimSpace(st.prompt) != ""
				a.button("auto-save", locales.Save(), "", true).Disabled(!canSave).OnClick(func() {
					defer a.touch()
					a.do(a.C.UpsertAutomation(proto.Automation{
						ID:       st.editID,
						Name:     st.name,
						Schedule: st.schedule,
						Prompt:   st.prompt,
						Cwd:      st.cwd,
						Mode:     "auto",
						Enabled:  true,
					}))
					st.formOpen = false
					st.editID, st.name, st.prompt = "", "", ""
				})
			})
		})
	})
}

func (a *App) automationRow(it proto.Automation) {
	p := a.p
	ui.Row().Key("auto:"+it.ID).Style(s.Padding(12, 16), s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(it.Name).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"))
				ui.Text(it.Schedule).Style(s.Font("monospace"), s.FontSize(11.5), s.TextColor(p.OnSecondaryContainer), s.Padding(2, 7), s.Radius(6), s.Background(p.SecondaryContainer))
				if it.LastStatus == "ok" {
					ui.Text(locales.Succeeded()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.Plus))
				} else if it.LastStatus == "error" {
					ui.Text(locales.Failed()).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(p.Minus))
				}
			})
			ui.Text(it.Prompt).Style(s.FontSize(12.5), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.Ellipsis("…"))
			if !it.NextRunAt.IsZero() && it.Enabled {
				ui.Textf("%s · %s", home(it.Cwd), it.NextRunAt.Local().Format("01-02 15:04")).Style(s.FontSize(11.5), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
			} else {
				ui.Text(home(it.Cwd)).Style(s.FontSize(11.5), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
			}
		})
		if it.LastSessionID != "" {
			a.iconButton("auto-open:"+it.ID, "arrow-right", locales.Open()).OnClick(func() {
				defer a.touch()
				a.automationsOpen = false
				a.navPage = "sessions"
				a.do(a.C.Open(it.LastSessionID))
			})
		}
		a.iconButton("auto-run:"+it.ID, "clock-play", locales.RunNow()).OnClick(func() {
			defer a.touch()
			a.do(a.C.RunAutomation(it.ID))
		})
		en := it.Enabled
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep en in a *ui.Signal and pass it
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		a.switchFor(en, it.Name, func(v bool) {
			it.Enabled = v
			a.do(a.C.UpsertAutomation(it))
		})
		a.iconButton("auto-del:"+it.ID, "trash", locales.Delete()).OnClick(func() {
			defer a.touch()
			a.automationsUI.deletingID = it.ID
			a.automationsUI.deletingName = it.Name
		})
	})
}

func (a *App) automationDeleteDialog() {
	st := &a.automationsUI
	open := st.deletingID != ""
	if !open {
		return
	}
	p := a.p
	// TODO(mygo 1.0): ui.DialogBase takes a signal in 1.0, not a pointer: keep open in a *ui.Signal and pass it
	openS := a.openSig(&open)
	ui.DialogBase(openS, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(p.Scrim))
		panel.Style(s.Width(400)).Style(s.Padding(24)).Style(s.Radius(28)).Style(s.Background(p.SurfaceContainerHigh)).Label(locales.DeleteAutomationTitle(st.deletingName))
		elevation3(panel, p).Children(func() {
			ui.Text(locales.DeleteAutomationTitle(st.deletingName)).Style(s.FontSize(20), s.FontWeight(500), s.TextColor(p.OnSurface))
			ui.Text(locales.DeleteAutomationBody()).Style(s.FontSize(13.5), s.LineHeight(1.5), s.TextColor(p.OnSurfaceVariant), s.Margin(12, 0, 20, 0))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				cancel := a.button("auto-del-cancel", locales.Cancel(), "esc", false)
				cancel.Ref(a.autoFocus())
				cancel.OnClick(func() {
					defer a.touch()
					st.deletingID, st.deletingName = "", ""
				})
				a.dangerButton("auto-del-ok", locales.Delete(), "").OnClick(func() {
					defer a.touch()
					a.do(a.C.DeleteAutomation(st.deletingID))
					st.deletingID, st.deletingName = "", ""
				})
			})
		})
	})
	if !open {
		st.deletingID, st.deletingName = "", ""
	}
}
