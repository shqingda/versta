package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
)

// remark is a comment on a line of the diff, kept until the batch goes
// to the agent.
type remark struct {
	path string
	line int  // from 1, in the file as it is, or as it was when old
	old  bool // the line was removed
	code string
	text string
}

func (r remark) at() string { return fmt.Sprintf("%s\x00%d:%v", r.path, r.line, r.old) }

// lineRemark is the remark a diff line would take.
func lineRemark(path string, d *fileDiff, e edit) remark {
	if e.op == '-' {
		return remark{path: path, line: e.a + 1, old: true, code: d.old[e.a]}
	}
	return remark{path: path, line: e.b + 1, code: d.new[e.b]}
}

// remarksAt shows the remarks on a line, and the field one is written in.
func (a *App) remarksAt(at remark) {
	if len(a.rv.remarks) == 0 && a.rv.writing == "" {
		return
	}
	atKey := at.at()
	p := a.p
	// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	for i, r := range a.rv.remarks {
		if r.at() != atKey {
			continue
		}
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Key(fmt.Sprintf("remark:%d", i)).Style(s.Margin(4, 12, 4, 92), s.Padding(8, 8, 8, 12), s.Gap(8), s.Radius(12), s.Background(p.SurfaceContainerLow), s.Align(s.Start)).Children(func() {
			sym("message", 14, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(r.text).Style(s.FontSize(13), s.TextColor(p.OnSurface), s.Grow(1), s.MinWidth(0)).Selectable()
			// TODO(mygo 1.0): this handler changes a.rv.remarks, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			a.iconPill(fmt.Sprintf("unremark:%d", i), "x", locales.RemoveRemark()).Style(s.Width(24), s.Height(24)).OnClick(func() {
				defer a.touch()
				a.rv.remarks = append(a.rv.remarks[:i:i], a.rv.remarks[i+1:]...)
			})
		})
	}
	if a.rv.writing != atKey {
		return
	}
	// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .Border(p.Primary.Alpha(.55)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Key("remark-new").Style(s.Margin(4, 12, 4, 92), s.Padding(6, 6, 6, 12), s.Gap(6), s.Radius(12), s.Background(p.SurfaceContainerHigh), s.BorderWidth(1), s.BorderColor(p.Primary.Alpha(.55)), s.Align(s.Center)).Children(func() {
		// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep a.rv.remarkDraft in a *ui.Signal and pass it
		// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		a.textInput(&a.rv.remarkDraft).
			Placeholder(locales.RemarkPlaceholder()).
			OnTextKey(func(k ui.TextKey) bool {
				a.rv.remarkDraft = k.Text()
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					a.addRemark(at)
					return true
				}
				return false
			}).Ref(&a.rv.remarkInput.el).Label(locales.AddRemark()).
			Style(s.PlaceholderColor(p.OnSurfaceVariant), s.FontSize(13), s.TextColor(p.OnSurface), s.Grow(1), s.MinWidth(0), s.SingleLine(true))

		// TODO(mygo 1.0): this handler changes a.rv.writing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.barButton("remark-cancel", "x", locales.Cancel(), func() {}).Style(s.Height(24)).OnClick(func() {
			defer a.touch()
			a.rv.writing = ""
		})
		a.barButton("remark-add", "plus", locales.AddIt(), func() {}).Style(s.Height(24)).Disabled(strings.TrimSpace(a.rv.remarkDraft) == "").OnClick(func() {
			defer a.touch()
			a.addRemark(at)
		})
	})
}

// writeRemark opens the field for a remark on a line.
func (a *App) writeRemark(at remark) {
	a.rv.writing, a.rv.remarkDraft = at.at(), ""
	a.rv.remarkInput.Focus()
}

func (a *App) addRemark(at remark) {
	text := strings.TrimSpace(a.rv.remarkDraft)
	if text == "" {
		return
	}
	at.text = text
	a.rv.remarks = append(a.rv.remarks, at)
	a.rv.writing, a.rv.remarkDraft = "", ""
}

// remarksBar holds the batch of remarks over the panel's foot.
func (a *App) remarksBar() {
	if len(a.rv.remarks) == 0 {
		return
	}
	p := a.p
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): .BorderColor(p.OutlineVariant.Alpha(.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Row().Style(s.Height(42), s.NoShrink(true), s.Padding(0, 10, 0, 14), s.Gap(8), s.Align(s.Center), s.Background(p.SurfaceContainerLow), s.BorderColor(p.OutlineVariant.Alpha(.20)), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		sym("message", 14, p.OnSurfaceVariant)
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.RemarkCount(fmt.Sprint(len(a.rv.remarks)))).Style(s.FontSize(13), s.TextColor(p.OnSurfaceVariant))
		ui.Spacer()
		// TODO(mygo 1.0): this handler changes a.rv.remarks, a.rv.writing, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.barButton("remarks-clear", "trash", locales.ClearRemarks(), func() {}).Style(s.Height(26)).OnClick(func() {
			defer a.touch()
			a.rv.remarks, a.rv.writing = nil, ""
		})
		a.barButton("remarks-send", "send", locales.SendRemarks(), func() {}).Style(s.Height(26)).OnClick(func() {
			defer a.touch()
			a.sendRemarks()
		})
	})
}

// sendRemarks sends the remarks as one prompt, each with its place and
// the line it is on.
func (a *App) sendRemarks() {
	var b strings.Builder
	b.WriteString(locales.RemarksIntro())
	for _, r := range a.rv.remarks {
		dir, base := a.splitPath(r.path)
		where := fmt.Sprintf("%s%s:%d", dir, base, r.line)
		if r.old {
			where += " (" + locales.RemovedLine() + ")"
		}
		fmt.Fprintf(&b, "\n\n`%s`\n> %s\n%s", where, strings.TrimSpace(r.code), r.text)
	}
	cmds, err := a.C.Prompt(b.String())
	if a.do(cmds, err); err == nil {
		a.rv.remarks, a.rv.writing = nil, ""
	}
}
