package app

import (
	"hash/fnv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/shqingda/stratum/locales"
)

// mdThemes caches Markdown themes keyed by a compact palette signature.
var mdThemes = map[string]*markdown.Theme{}

func paletteSignature(p *Palette) string {
	return FormatHex(p.Surface) + "|" + FormatHex(p.Primary) + "|" + FormatHex(p.SurfaceContainerLow) + "|" + FormatHex(p.OnSurface)
}

// mdTheme builds an M3 tonal Markdown theme with semantic syntax highlighting
// harmonized with the active HCT palette.
func mdTheme(p *Palette, t *ui.Theme) *markdown.Theme {
	sig := paletteSignature(p)
	if th, ok := mdThemes[sig]; ok {
		return th
	}
	code := editor.DefaultTheme(t)
	code.Tokens = [len(code.Tokens)]editor.TokenStyle{}
	set := func(k editor.TokenKind, s editor.TokenStyle) { code.Tokens[k] = s }
	kwTone, strTone, fnTone := 42.0, 38.0, 44.0
	if p.Dark {
		kwTone, strTone, fnTone = 78.0, 76.0, 80.0
	}
	seedH := HctFromColor(p.Seed).Hue
	chroma := 46.0
	if p.Style == ColorStyleMonochrome {
		chroma = 0
	}
	kwColor := HctFrom(seedH, chroma, kwTone).Color()
	strColor := HctFrom(sanitizeDegrees(seedH+110), chroma*0.85, strTone).Color()
	numColor := HctFrom(sanitizeDegrees(seedH+210), chroma*0.85, fnTone).Color()
	set(editor.TokenKeyword, editor.TokenStyle{Color: kwColor, Bold: true})
	set(editor.TokenString, editor.TokenStyle{Color: strColor})
	set(editor.TokenComment, editor.TokenStyle{Color: p.OnSurfaceVariant, Italic: true})
	set(editor.TokenNumber, editor.TokenStyle{Color: numColor})
	set(editor.TokenConstant, editor.TokenStyle{Color: numColor})
	set(editor.TokenPunctuation, editor.TokenStyle{Color: p.OnSurfaceVariant})
	set(editor.TokenOperator, editor.TokenStyle{Color: p.Primary})
	set(editor.TokenHeading, editor.TokenStyle{Color: p.Primary, Bold: true})
	set(editor.TokenInserted, editor.TokenStyle{Color: p.Plus})
	set(editor.TokenDeleted, editor.TokenStyle{Color: p.Minus})
	set(editor.TokenInvalid, editor.TokenStyle{Color: p.Error})
	th := &markdown.Theme{
		FontSize: 14.5, LineHeight: 1.6, CodeLineHeight: 1.55,
		Text: p.OnSurface, Muted: p.OnSurfaceVariant, Link: p.Primary, Strong: p.OnSurface, LinkWeight: 600,
		Code: p.OnSurface, CodeBackground: p.SurfaceContainerHigh, CodeSize: 13.0 / 14.5,
		CodeBlockBackground: p.SurfaceContainerLow, CodeBlockBorder: p.OutlineVariant, CodeBlockRadius: 12, CodeBlockPadding: 12.0 / 14.5,
		CodeColors: mdCode(code), QuoteBar: p.Primary, QuoteText: p.OnSurfaceVariant, Rule: p.OutlineVariant,
		TableBorder: p.OutlineVariant, TableHeader: p.SurfaceContainerHigh, Checkbox: p.Primary,
	}
	if len(mdThemes) > 32 {
		clear(mdThemes)
	}
	mdThemes[sig] = th
	return th
}

// copied holds when each code block, by its code, was last copied.
var copied = map[uint64]time.Time{}

// codeBlock renders a fenced code block inside an M3 SurfaceContainerLow container
// with an integrated header bar and accessible copy button.
func (a *App) codeBlock(b *markdown.CodeBlockView) {
	c := ui.Current()
	p := a.p
	copyButton := func() ui.Element {
		h := fnv.New64a()
		h.Write([]byte(b.Code()))
		key := h.Sum64()
		done := c.Now().Sub(copied[key]) < 2*time.Second
		btn := ui.ButtonBase().Style(style.Width(28), style.Height(28), style.Radius(8), style.Align(style.Center), style.Justify(style.Center)).Label(locales.CopyCode()).Tooltip(locales.Copy()).Disabled(b.Open)
		m3Focus(btn, p)
		m3State(btn, p, style.Transparent, done)
		btn.Children(func() {
			// TODO(mygo 1.0): transitions are the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…), in 1.0
			// TODO(mygo 1.0): an element's transition is the attribute ui.Animate(&ui.Transition{…}), with s.Enter(…) and s.Exit(…) in 1.0: as the old one, name Position, Size, Colors and Shadow where it named nothing, and give it Animation: ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut} where it had no Duration (see docs/ui/migration.md#animation)
			// TODO(mygo 1.0): ui.Motion is gone: an element enters and exits with the attributes s.Enter(…) and s.Exit(…), animated by ui.Animate(…) (see docs/ui/migration.md#animation)
			ui.Box().Style(a.enterAs(done, ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, style.Opacity(0), style.Scale(.7)), style.Position(style.Absolute), style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center)).
				Key(done).Children(func() {
				if done {
					sym("check", 14, p.Plus)
				} else {
					sym("copy", 14, p.OnSurfaceVariant)
				}
			})
		})
		// TODO(mygo 1.0): this handler changes copied[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		btn.OnClick(func() {
			defer a.touch()
			c.WriteClipboard(b.Code())
			copied[key] = c.Now()
			// TODO(mygo 1.0): c.After(d) asked for a frame later; c.After(d, fn) runs fn then (returning a cancel func): change state in fn
			c.After(2*time.Second, a.touch)
		})
		return btn
	}
	// TODO(mygo 1.0): .Background(p.SurfaceContainerLow) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Radius(16), style.Background(p.SurfaceContainerLow), style.Margin(10, 0, 12, 0), style.Overflow(style.Clip)).Children(func() {
		if b.Language == "" {
			b.Body()
			copyButton().Style(style.Position(style.Absolute)).Style(style.Top(6)).Style(style.Right(8))
			return
		}
		// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Row().Style(style.Height(34), style.Padding(0, 8, 0, 14), style.Align(style.Center), style.Background(p.SurfaceContainerHigh)).Children(func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(b.Language).Style(style.FontSize(12), style.FontWeight(500), style.TextColor(p.OnSurfaceVariant))
			ui.Spacer()
			copyButton()
		})
		b.Body()
	})
}

// mdCode is the code colors of markdown's code blocks, as code's.
func mdCode(code *editor.Theme) *markdown.CodeColors {
	cc := &markdown.CodeColors{Text: code.Text}
	for i, ts := range code.Tokens {
		cc.Tokens[i] = markdown.TokenStyle{Color: ts.Color, Italic: ts.Italic, Bold: ts.Bold}
	}
	return cc
}
