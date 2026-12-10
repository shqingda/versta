package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Palette holds the full Material You (Material Design 3) tonal role tokens
// generated from a single seed color via the Go HCT engine.
type Palette struct {
	Dark      bool
	Style     ColorStyle
	Seed      s.Color
	PureBlack bool

	// Tonal surface hierarchy
	Surface                 s.Color
	SurfaceDim              s.Color
	SurfaceBright           s.Color
	SurfaceContainerLowest  s.Color
	SurfaceContainerLow     s.Color
	SurfaceContainer        s.Color
	SurfaceContainerHigh    s.Color
	SurfaceContainerHighest s.Color

	// Accent & semantic roles
	Primary              s.Color
	OnPrimary            s.Color
	PrimaryContainer     s.Color
	OnPrimaryContainer   s.Color
	Secondary            s.Color
	OnSecondary          s.Color
	SecondaryContainer   s.Color
	OnSecondaryContainer s.Color
	Tertiary             s.Color
	OnTertiary           s.Color
	TertiaryContainer    s.Color
	OnTertiaryContainer  s.Color
	Error                s.Color
	OnError              s.Color
	ErrorContainer       s.Color
	OnErrorContainer     s.Color

	// Content & structural boundaries
	OnSurface        s.Color
	OnSurfaceVariant s.Color
	Outline          s.Color
	OutlineVariant   s.Color
	InverseSurface   s.Color
	InverseOnSurface s.Color
	InversePrimary   s.Color
	Scrim            s.Color

	// Interactive state overlays & semantic status/diff roles
	Hover            s.Color
	Sel              s.Color
	Plus             s.Color
	PlusContainer    s.Color
	Minus            s.Color
	MinusContainer   s.Color
	Warning          s.Color
	WarningContainer s.Color
}

var (
	defaultSeed, _ = ParseSeedHex(DefaultSeedHex)
	light          = SeededPalette(defaultSeed, false, ColorStyleSoft, false)
	dark           = SeededPalette(defaultSeed, true, ColorStyleSoft, false)
)

// PaletteFor returns the default Material You palette for an appearance.
func PaletteFor(isDark bool) *Palette {
	if isDark {
		return dark
	}
	return light
}

// PaletteLerp smoothly interpolates between light and dark default palettes in Oklab space.
func PaletteLerp(t float32) *Palette {
	return PaletteLerpBetween(light, dark, t)
}

// PaletteLerpBetween interpolates between a (0) and b (1) using Oklab.
func PaletteLerpBetween(a, b *Palette, t float32) *Palette {
	if t <= 0.001 {
		return a
	}
	if t >= 0.999 {
		return b
	}
	mix := func(x, y s.Color) s.Color { return x.MixOklab(y, t) }
	darkMode := t >= 0.5
	style := a.Style
	pureBlack := a.PureBlack
	if darkMode {
		style = b.Style
		pureBlack = b.PureBlack
	}
	return &Palette{
		Dark:                    darkMode,
		Style:                   style,
		Seed:                    mix(a.Seed, b.Seed),
		PureBlack:               pureBlack,
		Surface:                 mix(a.Surface, b.Surface),
		SurfaceDim:              mix(a.SurfaceDim, b.SurfaceDim),
		SurfaceBright:           mix(a.SurfaceBright, b.SurfaceBright),
		SurfaceContainerLowest:  mix(a.SurfaceContainerLowest, b.SurfaceContainerLowest),
		SurfaceContainerLow:     mix(a.SurfaceContainerLow, b.SurfaceContainerLow),
		SurfaceContainer:        mix(a.SurfaceContainer, b.SurfaceContainer),
		SurfaceContainerHigh:    mix(a.SurfaceContainerHigh, b.SurfaceContainerHigh),
		SurfaceContainerHighest: mix(a.SurfaceContainerHighest, b.SurfaceContainerHighest),
		Primary:                 mix(a.Primary, b.Primary),
		OnPrimary:               mix(a.OnPrimary, b.OnPrimary),
		PrimaryContainer:        mix(a.PrimaryContainer, b.PrimaryContainer),
		OnPrimaryContainer:      mix(a.OnPrimaryContainer, b.OnPrimaryContainer),
		Secondary:               mix(a.Secondary, b.Secondary),
		OnSecondary:             mix(a.OnSecondary, b.OnSecondary),
		SecondaryContainer:      mix(a.SecondaryContainer, b.SecondaryContainer),
		OnSecondaryContainer:    mix(a.OnSecondaryContainer, b.OnSecondaryContainer),
		Tertiary:                mix(a.Tertiary, b.Tertiary),
		OnTertiary:              mix(a.OnTertiary, b.OnTertiary),
		TertiaryContainer:       mix(a.TertiaryContainer, b.TertiaryContainer),
		OnTertiaryContainer:     mix(a.OnTertiaryContainer, b.OnTertiaryContainer),
		Error:                   mix(a.Error, b.Error),
		OnError:                 mix(a.OnError, b.OnError),
		ErrorContainer:          mix(a.ErrorContainer, b.ErrorContainer),
		OnErrorContainer:        mix(a.OnErrorContainer, b.OnErrorContainer),
		OnSurface:               mix(a.OnSurface, b.OnSurface),
		OnSurfaceVariant:        mix(a.OnSurfaceVariant, b.OnSurfaceVariant),
		Outline:                 mix(a.Outline, b.Outline),
		OutlineVariant:          mix(a.OutlineVariant, b.OutlineVariant),
		InverseSurface:          mix(a.InverseSurface, b.InverseSurface),
		InverseOnSurface:        mix(a.InverseOnSurface, b.InverseOnSurface),
		InversePrimary:          mix(a.InversePrimary, b.InversePrimary),
		Scrim:                   mix(a.Scrim, b.Scrim),
		Hover:                   mix(a.Hover, b.Hover),
		Sel:                     mix(a.Sel, b.Sel),
		Plus:                    mix(a.Plus, b.Plus),
		PlusContainer:           mix(a.PlusContainer, b.PlusContainer),
		Minus:                   mix(a.Minus, b.Minus),
		MinusContainer:          mix(a.MinusContainer, b.MinusContainer),
		Warning:                 mix(a.Warning, b.Warning),
		WarningContainer:        mix(a.WarningContainer, b.WarningContainer),
	}
}

// Theme maps an M3 Palette onto mygo's stock widgets.
func Theme(p *Palette, isDark bool) *ui.Theme {
	t := ui.LightTheme()
	if isDark {
		t = ui.DarkTheme()
	}
	t.Background = p.SurfaceContainer
	t.Surface = p.Surface
	t.SurfaceHover = p.Surface.MixOklab(p.OnSurface, .06)
	t.SurfacePressed = p.Surface.MixOklab(p.OnSurface, .10)
	t.Border = p.OutlineVariant
	t.Text, t.TextMuted = p.OnSurface, p.OnSurfaceVariant
	t.Accent, t.AccentText = p.Primary, p.OnPrimary
	t.AccentHover = p.Primary.MixOklab(p.OnPrimary, .10)
	t.AccentPressed = p.Primary.MixOklab(p.OnPrimary, .18)
	t.Danger, t.Success = p.Error, p.Plus
	t.Selection = p.Primary.Alpha(.22)
	t.Focus = p.Primary.Alpha(.65)
	t.Inverse, t.InverseText = p.InverseSurface, p.InverseOnSurface
	t.Radius = 12
	t.FontSize = 14
	return t
}

// elevation2 gives transient overlays (menus, popovers) a single soft M3 lift
// without wireframe borders.
func elevation2(e ui.Element, p *Palette) ui.Element {
	if p.Dark {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return e.Style(s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: -2, Color: s.RGBA(0, 0, 0, .42)}))
	}
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	return e.Style(s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 16, Spread: -2, Color: s.RGBA(0, 0, 0, .08)}))
}

// elevation3 gives top-layer modal dialogs and SearchView clean tonal lift
// without borders.
func elevation3(e ui.Element, p *Palette) ui.Element {
	if p.Dark {
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		return e.Style(s.Shadow(s.BoxShadow{X: 0, Y: 14, Blur: 36, Spread: -4, Color: s.RGBA(0, 0, 0, .55)}))
	}
	// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
	return e.Style(s.Shadow(s.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: -4, Color: s.RGBA(0, 0, 0, .14)}))
}

// disclosureChevron smoothly rotates 0°↔90° with Material 3 standard easing.
func disclosureChevron(key string, open bool, size float32, col s.Color, attrs ...s.Attr) {
	target := float32(0)
	if open {
		target = 90
	}
	wrap := ui.Box().Key("chev:"+key).Style(s.Width(size+2), s.Height(size+2), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true))
	// TODO(mygo 1.0): animations keyed on an element are gone: make an animated value once (ui.AnimateTo, ui.Spring) or animate the element's style with ui.Animate(…)
	deg := theApp.animLive("chev:"+key, target, ui.Animation{Duration: 200 * time.Millisecond, Ease: easeStandard}, false)
	// TODO(mygo 1.0): transforms are attributes in 1.0 (s.X, s.Y, s.Scale, s.Rotate…, or s.Pose(s.Transform{…})), animated with ui.Animate(…); ui.Transforms([]s.Transform{…}) composes them in the order given, as the calls did
	wrap.Style(s.Rotate(deg)).Style(attrs...).Children(func() {
		sym("chevron-right", size, col)
	})
}

// emptyState draws a calm M3 tonal placeholder across panes and destination stages.
func emptyState(p *Palette, icon, title, subtitle string, action func()) {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(28, 24), s.Gap(10)).Children(func() {
		if icon != "" {
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Box().Style(s.Width(44), s.Height(44), s.Radius(14), s.Background(p.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				sym(icon, 22, p.OnSurfaceVariant)
			})
		}
		if title != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(title).Style(s.FontSize(14.5), s.FontWeight(600), s.TextColor(p.OnSurface), s.TextAlign(s.Center), s.MaxWidth(300))
		}
		if subtitle != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(subtitle).Style(s.FontSize(13), s.LineHeight(1.5), s.TextColor(p.OnSurfaceVariant), s.TextAlign(s.Center), s.MaxWidth(300))
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if action != nil {
			ui.Box().Style(s.Margin(6, 0, 0, 0)).Children(action)
		}
	})
}

// projectBadgeColor derives a harmonized HCT accent color for a project folder
// harmonized with the active seed color hue.
func projectBadgeColor(name string, p *Palette) s.Color {
	seedH := HctFromColor(p.Seed).Hue
	var h uint32
	for i := 0; i < len(name); i++ {
		h = h*31 + uint32(name[i])
	}
	hue := sanitizeDegrees(seedH + float64(h%6)*48.0)
	chroma := 42.0
	if p.Style == ColorStyleMonochrome {
		chroma = 0
	}
	tone := 42.0
	if p.Dark {
		tone = 74.0
	}
	return HctFrom(hue, chroma, tone).Color()
}

// projectSwatch draws a tonal rounded square project badge (replaces Apple halo dot).
func projectSwatch(p *Palette, name string) {
	col := projectBadgeColor(name, p)
	// TODO(mygo 1.0): .Background(col) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Box().Style(s.Width(10), s.Height(10), s.Radius(3), s.Background(col), s.NoShrink(true))
}
