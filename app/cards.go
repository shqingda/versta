package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/locales"
)

type diffLine struct {
	text   string
	sign   string
	number int
}

type cardDiff struct {
	oldText, newText string
	lines            []diffLine
	replaced         bool
	lineEndings      bool
	added, removed   int
}

// diffLines keeps line endings in the comparison, including a missing final newline.
func diffLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.SplitAfter(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func lineDiff(oldText, newText string) (lines []diffLine, replaced bool) {
	old, next := diffLines(oldText), diffLines(newText)
	add := func(text, sign string, number int) {
		lines = append(lines, diffLine{text, sign, number})
	}
	// Bound the LCS table; large edits still show all removed and added lines.
	if len(old)+len(next) > 2000 {
		for i, text := range old {
			add(text, "−", i+1)
		}
		for i, text := range next {
			add(text, "+", i+1)
		}
		return lines, true
	}
	width := len(next) + 1
	lcs := make([]uint16, (len(old)+1)*width)
	for i := len(old) - 1; i >= 0; i-- {
		for j := len(next) - 1; j >= 0; j-- {
			if old[i] == next[j] {
				lcs[i*width+j] = 1 + lcs[(i+1)*width+j+1]
			} else {
				lcs[i*width+j] = max(lcs[(i+1)*width+j], lcs[i*width+j+1])
			}
		}
	}
	for i, j := 0, 0; i < len(old) || j < len(next); {
		switch {
		case i < len(old) && j < len(next) && old[i] == next[j]:
			add(next[j], "", j+1)
			i++
			j++
		case i < len(old) && (j == len(next) || lcs[(i+1)*width+j] >= lcs[i*width+j+1]):
			add(old[i], "−", i+1)
			i++
		default:
			add(next[j], "+", j+1)
			j++
		}
	}
	return lines, false
}

// parsedCard caches decoded tool arguments and validated output rows so
// steady 60-120fps frames avoid repeating json.Unmarshal and regex scans.
type parsedCard struct {
	argsLen int
	outLen  int
	kind    string // "diff", "shell", "rows", "plain"
	path    string
	oldText string
	newText string
	note    string
	line    int
	rows    []string
	count   int
}

func (a *App) cachedCard(e *client.Entry) parsedCard {
	if e.CallID != "" && a.cardCache != nil {
		if pc, ok := a.cardCache.Get(e.CallID); ok && pc.argsLen == len(e.Args) && pc.outLen == len(e.Output) {
			return pc
		}
	}
	pc := parsedCard{argsLen: len(e.Args), outLen: len(e.Output), kind: "plain"}
	switch e.Text {
	case "edit_file", "write_file":
		if !e.Failed {
			var args struct {
				Path       string
				OldText    *string `json:"old_text"`
				NewText    *string `json:"new_text"`
				Content    *string
				ReplaceAll bool `json:"replace_all"`
			}
			if json.Unmarshal(e.Args, &args) == nil && args.Path != "" {
				if e.Text == "write_file" && args.Content != nil {
					suffix := fmt.Sprintf(" %s (%d lines)", args.Path, strings.Count(*args.Content, "\n")+1)
					if e.Output == "Created"+suffix || e.Output == "Wrote"+suffix {
						pc.kind, pc.path, pc.newText, pc.note, pc.line = "diff", args.Path, *args.Content, locales.NewFile(), 1
					}
				} else if e.Text == "edit_file" && args.OldText != nil && *args.OldText != "" && args.NewText != nil {
					if n, line := editReplacements(e.Output, args.Path); n == 1 || (n > 1 && args.ReplaceAll) {
						note := ""
						if n > 1 {
							note = locales.ReplacedTimes(n)
						}
						pc.kind, pc.path, pc.oldText, pc.newText, pc.note, pc.line = "diff", args.Path, *args.OldText, *args.NewText, note, line
					}
				}
			}
		}
	case "shell":
		var args struct{ Command string }
		if json.Unmarshal(e.Args, &args) == nil && strings.TrimSpace(args.Command) != "" {
			pc.kind = "shell"
		}
	case "search", "list_dir":
		if !e.Failed {
			if rows, count, ok := resultRows(e); ok {
				pc.kind, pc.rows, pc.count = "rows", rows, count
			}
		}
	}
	if e.CallID != "" {
		if a.cardCache == nil {
			a.cardCache = newLRU[string, parsedCard](512)
		}
		a.cardCache.Put(e.CallID, pc)
	}
	return pc
}

func (a *App) card(e *client.Entry) {
	if !e.Done || e.Skipped || e.Output == "" || !strings.HasPrefix(strings.TrimSpace(string(e.Args)), "{") {
		a.step(e)
		return
	}
	pc := a.cachedCard(e)
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch pc.kind {
	case "diff":
		a.diffCard(e, pc.path, pc.oldText, pc.newText, pc.note, pc.line)
		return
	case "shell":
		a.shellCard(e)
		return
	case "rows":
		if a.cardStep(e, locales.Results(pc.count), false) {
			a.cardOutput("out:"+e.CallID, func() {
				for _, row := range pc.rows {
					// TODO(mygo 1.0): .TextColor(a.p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(row).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(a.p.OnSurfaceVariant), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Selectable().PreserveSpaces().Tooltip(row)
				}
			})
		}
		return
	}
	a.step(e)
}

// editReplacements reads edit_file's output: how many places it changed
// and, for one, the line the change starts at (0 when it does not say).
func editReplacements(output, path string) (n, line int) {
	rest, ok := strings.CutPrefix(output, "Edited "+path+" (")
	if !ok {
		return 0, 0
	}
	if _, err := fmt.Sscanf(rest, "%d replacement", &n); err != nil || n < 1 {
		return 0, 0
	}
	switch {
	case n != 1 && rest == fmt.Sprintf("%d replacements)", n):
	case n == 1 && rest == "1 replacement)":
	case n == 1:
		if _, err := fmt.Sscanf(rest, "1 replacement at line %d)", &line); err != nil || line < 1 || rest != fmt.Sprintf("1 replacement at line %d)", line) {
			return 0, 0
		}
	default:
		return 0, 0
	}
	return n, line
}

// diffCard shows an edit: first is the file's line the texts start at,
// 0 when unknown, and the lines are then counted within the texts.
func (a *App) diffCard(e *client.Entry, path, oldText, newText, note string, first int) {
	c := ui.Current(
	// In a finished turn's work an edit is one line that opens to its card.
	)
	p := a.p

	if a.inWork && !a.editLine(e, path, oldText, newText) {
		return
	}
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	box := ui.Column().Key("card:"+e.CallID).Style(s.Margin(8, 0, 14, 0), s.Radius(16), s.Background(p.SurfaceContainerLow), s.Overflow(s.Clip))
	box.ContextMenu(a.menuBuild(func(m *ui.Menu) {
		// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
		if path != "" {
			m.Item(locales.CopyPath()).OnClick(func() {
				defer a.touch()
				c.WriteClipboard(path)
			})
		}
	}))
	// TODO(mygo 1.0): ui.Local is gone: make the state in the component with ui.NewSignal, and clean up with ui.OnCleanup
	if a.cardDiffs == nil {
		a.cardDiffs = map[string]*cardDiff{}
	}
	diff := a.cardDiffs[e.CallID]
	if diff == nil {
		diff = &cardDiff{}
		a.cardDiffs[e.CallID] = diff
	}
	if diff.lines == nil || diff.oldText != oldText || diff.newText != newText {
		*diff = cardDiff{oldText: oldText, newText: newText}
		diff.lines, diff.replaced = lineDiff(oldText, newText)
		diff.lineEndings = oldText != newText && strings.ReplaceAll(oldText, "\r\n", "\n") == strings.ReplaceAll(newText, "\r\n", "\n")
		for _, line := range diff.lines {
			if line.sign == "+" {
				diff.added++
			} else if line.sign == "−" {
				diff.removed++
			}
		}
	}
	lines := diff.lines
	if diff.replaced {
		note = strings.TrimPrefix(note+" · "+locales.ReplacedWhole(), " · ")
		note = strings.TrimPrefix(note, "· ")
	}
	if diff.lineEndings {
		if note != "" {
			note += " · "
		}
		note += locales.LineEndingsChanged()
	}
	box.Children(func() {
		ui.Row().Style(s.Height(38), s.Padding(0, 10, 0, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
			sym("pencil", 15, p.OnSurfaceVariant)
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(path).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0)).Tooltip(path)
			// TODO(mygo 1.0): .TextColor(p.Plus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("+%d", diff.added).Style(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.Plus), s.NoShrink(true))
			// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Textf("−%d", diff.removed).Style(s.Font("monospace"), s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.Minus), s.NoShrink(true))
			ui.Spacer()
			a.fileUndo(e, path)
		})
		if note != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(note).Style(s.FontSize(12.5), s.TextColor(p.OnSurfaceVariant), s.Padding(0, 12, 6, 12))
		}
		limit := min(12, len(lines))
		if a.opened[e.CallID] {
			limit = len(lines)
		}
		// TODO(mygo 1.0): .BorderColor(p.OutlineVariant.Alpha(.20)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Background(p.SurfaceContainerLowest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Column().Style(s.BorderColor(p.OutlineVariant.Alpha(.20)), s.Background(p.SurfaceContainerLowest), s.BorderWidth(1, 0, 0, 0)).Children(func() {
			bgAlpha := float32(.20)
			if p.Dark {
				bgAlpha = .14
			}
			// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			for _, line := range lines[:limit] {
				bg, signColor := s.Transparent, p.OnSurfaceVariant
				if line.sign == "+" {
					bg, signColor = p.PlusContainer.Alpha(bgAlpha), p.Plus
				} else if line.sign == "−" {
					bg, signColor = p.MinusContainer.Alpha(bgAlpha), p.Minus
				}
				ui.Row().Style(s.Height(20)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant.Alpha(.65)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					num := ui.Text(strconv.Itoa(line.number+max(first, 1)-1)).Style(s.Width(34), s.NoShrink(true), s.Padding(0, 4, 0, 6), s.Font("monospace"), s.FontSize(12.5), s.FixedLineHeight(20), s.TextColor(p.OnSurfaceVariant.Alpha(.65)), s.TextAlign(s.End))
					if first == 0 {
						num.Tooltip(locales.LineNumberInArgs())
					}
					// TODO(mygo 1.0): .TextColor(signColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(line.sign).Style(s.Width(14), s.Height(20), s.NoShrink(true), s.Font("monospace"), s.FontSize(12.5), s.FixedLineHeight(20), s.TextColor(signColor), s.Background(bg))
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					text := ui.Text(strings.TrimSuffix(line.text, "\n")).Style(s.Grow(1), s.MinWidth(0), s.Height(20), s.Padding(0, 6), s.Font("monospace"), s.FontSize(12.5), s.FixedLineHeight(20), s.TextColor(p.OnSurface), s.Background(bg), s.SingleLine(true)).PreserveSpaces().Selectable()
					if !strings.HasSuffix(line.text, "\n") {
						text.Tooltip(locales.NoNewlineAtEnd())
					}
				})
			}
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(lines) > 12 {
			label := locales.ShowMoreLines(len(lines) - 12)
			if a.opened[e.CallID] {
				label = locales.ShowLess()
			}
			// TODO(mygo 1.0): this handler changes a.opened[e.CallID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.ButtonBase().Key("expand").Label(label).Style(s.Height(30)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.Primary) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.Primary), s.Padding(6, 12))
			}).OnClick(func() {
				defer a.touch()
				a.opened[e.CallID] = !a.opened[e.CallID]
			})
		}
	})
}

// cardStep keeps the existing step's dimensions, with a trailing result summary.
func (a *App) cardStep(e *client.Entry, summary string, failed bool) bool {
	c := ui.Current()
	p := a.p
	tool, _ := toolFor(e.Text)
	open := a.opened[e.CallID]
	row := ui.ButtonBase().Key("step:"+e.CallID).Style(s.Direction(s.Horizontal), s.Height(25), s.Gap(8), s.Align(s.Center)).Label(tool.verb + " " + e.Detail).Expanded(open)
	if e.Detail != "" || e.Output != "" {
		row.ContextMenu(a.menuBuild(func(m *ui.Menu) {
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if e.Detail != "" {
				m.Item(locales.CopyCommand()).OnClick(func() {
					defer a.touch()
					c.WriteClipboard(e.Detail)
				})
			}
			// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
			if e.Output != "" {
				m.Item(locales.CopyOutput()).OnClick(func() {
					defer a.touch()
					c.WriteClipboard(e.Output)
				})
			}
		}))
	}
	// TODO(mygo 1.0): this handler changes open, a.opened[e.CallID], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
	row.OnClick(func() {
		defer a.touch()
		open = !open
		a.opened[e.CallID] = open
	})
	row.Children(func() {
		ui.Box().Style(s.Width(16), s.Align(s.Center), s.Justify(s.Center)).Children(func() { sym(tool.symbol, 15, p.OnSurfaceVariant) })
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(tool.verb).Style(s.FontSize(13), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true), s.NoShrink(true))
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(e.Detail).Style(s.Font("monospace"), s.FontSize(12.5), s.TextColor(p.OnSurface), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0))
		ui.Spacer()
		color := p.OnSurfaceVariant
		if failed {
			color = p.Error
		}
		// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(summary).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(color), s.SingleLine(true), s.NoShrink(true))
		// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
		row.Group()
		disclosureChevron("card:"+e.CallID, open, 10, p.OnSurfaceVariant, reveal(open))
	})
	return open
}

func (a *App) cardOutput(key string, content func()) {
	// TODO(mygo 1.0): .Background(a.p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
	// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
	// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
	ui.Column().Key(key).Style(a.enter(ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, s.Opacity(0)), s.Padding(12, 14), s.Radius(16), s.Background(a.p.SurfaceContainerLow), s.Margin(2, 0, 8, 24)).
		Children(content)
}

func shellTail(output string) (lines []string, omitted int, exit string) {
	lines = strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	last := lines[len(lines)-1]
	if strings.HasPrefix(last, "[exit status ") && strings.HasSuffix(last, "]") {
		code := strings.TrimSuffix(strings.TrimPrefix(last, "[exit status "), "]")
		if n, err := strconv.Atoi(code); err == nil && n != 0 {
			exit = code
		}
	}
	if len(lines) > 20 {
		omitted = len(lines) - 20
		lines = lines[omitted:]
	}
	return lines, omitted, exit
}

func (a *App) shellCard(e *client.Entry) {
	lines, omitted, exit := shellTail(e.Output)
	summary := locales.Passed()
	if exit != "" {
		summary = locales.ExitCode(exit)
	}
	if e.Failed && summary == "" {
		summary = locales.Failed()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if a.cardStep(e, summary, exit != "" || e.Failed) {
		a.cardOutput("out:"+e.CallID, func() {
			if omitted > 0 {
				// TODO(mygo 1.0): .TextColor(a.p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.OmittedLines(omitted)).Style(s.FontSize(12.5), s.TextColor(a.p.OnSurfaceVariant))
			}
			for i, line := range lines {
				color := a.p.OnSurfaceVariant
				if exit != "" && i == len(lines)-1 {
					color = a.p.Error
				}
				// TODO(mygo 1.0): .TextColor(color) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(line).Style(s.Font("monospace"), s.FontSize(12.5), s.TextColor(color)).Selectable().PreserveSpaces()
			}
		})
	}
}

var searchLine = regexp.MustCompile(`^.+:[1-9][0-9]*:.*$`)
var searchFileLine = regexp.MustCompile(`^[1-9][0-9]*:.*$`)

// resultRows follows tools/search.go and files.go, falling back on clipped or malformed output.
func resultRows(e *client.Entry) (rows []string, count int, ok bool) {
	var args struct {
		Path, Pattern string
		Files         bool
	}
	if json.Unmarshal(e.Args, &args) != nil || strings.Contains(e.Output, " bytes cut …]") {
		return nil, 0, false
	}
	if e.Text == "search" && args.Pattern == "" {
		return nil, 0, false
	}
	if e.Text == "search" && e.Output == "No matches." {
		return []string{locales.NoMatches()}, 0, true
	}
	if e.Text == "list_dir" && e.Output == "(empty directory)" {
		return []string{locales.EmptyDir()}, 0, true
	}
	if e.Output == "" {
		return nil, 0, false
	}
	rows = strings.Split(strings.TrimSuffix(e.Output, "\n"), "\n")
	count = len(rows)
	for i, row := range rows {
		// ripgrep omits the filename when path names a single file.
		if row == "" || (e.Text == "search" && !args.Files && !searchLine.MatchString(row) && (args.Path == "" || !searchFileLine.MatchString(row))) {
			return nil, 0, false
		}
		if e.Text == "list_dir" && i == 1000 && i == len(rows)-1 && strings.HasPrefix(row, "[") && strings.HasSuffix(row, " more]") {
			n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(row, "["), " more]"))
			if err != nil || n < 1 {
				return nil, 0, false
			}
			count += n - 1
			rows[i] = locales.MoreItems(n)
		}
	}
	return rows, count, true
}

// fileUndo takes back, or redoes, what the card's turn did to its file.
func (a *App) fileUndo(e *client.Entry, path string) {
	p := a.p
	turn, abs := a.changedFile(e, path)
	reverted := turn != 0 && a.C.Changes.FileReverted(turn, abs)
	label, icon := locales.Undo(), "arrow-back-up"
	if reverted {
		label, icon = locales.Redo(), "arrow-forward-up"
	}
	b := ui.ButtonBase().Style(s.Direction(s.Horizontal), s.Height(28), s.Padding(0, 10), s.Gap(6), s.Radius(8), s.Align(s.Center)).Label(label + " " + path)
	m3Focus(b, p)
	switch {
	case turn == 0:
		b.Disabled(true).Tooltip(locales.TurnChangesLoading())
	case a.C.Busy:
		b.Disabled(true).Tooltip(locales.CantRestoreWhileRunning())
	default:
		tip := locales.UndoFileTip(path)
		if reverted {
			tip = locales.RedoFileTip(path)
		}
		b.Tooltip(tip)
		m3State(b, p, s.Transparent, false)
	}
	b.Children(func() {
		sym(icon, 14, p.OnSurfaceVariant)
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.OnSurfaceVariant), s.SingleLine(true))
	})
	b.OnClick(func() {
		defer a.touch()
		a.do(a.C.Revert(turn, abs, reverted))
	})
}

// changedFile finds the entry's file among its turn's recorded changes,
// whose paths are absolute.
func (a *App) changedFile(e *client.Entry, path string) (int64, string) {
	if e.Turn < 0 || e.Turn >= len(a.C.Turns) || a.C.Current == nil {
		return 0, ""
	}
	seq := a.C.Turns[e.Turn].Seq
	want := path
	if !filepath.IsAbs(want) {
		want = filepath.Join(a.C.Current.Cwd, want)
	}
	for _, t := range a.C.Changes.Turns {
		if t.TurnSeq != seq {
			continue
		}
		for _, f := range t.Files {
			if f.Path == want {
				return seq, f.Path
			}
		}
	}
	return 0, ""
}
