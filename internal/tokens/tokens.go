// Package tokens turns tokens/tokens.json, the one source of Versta's design
// tokens, into the CSS variables of the page and the constants of package
// theme, so that the page and Go use the same values.
package tokens

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/format"
	"slices"
	"strconv"
	"strings"
)

// Tokens are the groups of tokens.json.
type Tokens struct {
	Color  map[string]Themed  `json:"color"`
	Radius map[string]float64 `json:"radius"`
	Size   map[string]float64 `json:"size"`
	Blur   map[string]float64 `json:"blur"`
	Text   map[string]float64 `json:"text"`
	Font   map[string]string  `json:"font"`
	Motion Motion             `json:"motion"`
}

// Motion is how the UI moves, after the design's motion spec.
type Motion struct {
	// Duration is in ms; Ease are CSS easing functions, Ease["spring"]
	// the spring sampled as linear().
	Duration map[string]float64 `json:"duration"`
	Ease     map[string]string  `json:"ease"`
	// Spring is the spring's parameters, for a native UI: response in
	// seconds and damping ratio.
	Spring struct {
		Response float64 `json:"response"`
		Damping  float64 `json:"damping"`
	} `json:"spring"`
	// Distance is in px; Scale are factors.
	Distance map[string]float64 `json:"distance"`
	Scale    map[string]float64 `json:"scale"`
	// Reduce is reduced motion: no distance, scales of 1, durations of at
	// most DurationMax, and the spring's curve replaced by Ease[SpringEase].
	Reduce struct {
		DurationMax float64 `json:"durationMax"`
		SpringEase  string  `json:"springEase"`
	} `json:"reduce"`
}

// Themed is a CSS value in light and in dark mode.
type Themed struct {
	Light string `json:"light"`
	Dark  string `json:"dark"`
}

// Parse reads tokens.json.
func Parse(b []byte) (*Tokens, error) {
	var t Tokens
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, err
	}
	for name, c := range t.Color {
		if c.Light == "" || c.Dark == "" {
			return nil, fmt.Errorf("color %s needs light and dark", name)
		}
	}
	if _, ok := t.Motion.Ease[t.Motion.Reduce.SpringEase]; !ok {
		return nil, fmt.Errorf("motion.reduce.springEase %q is no ease", t.Motion.Reduce.SpringEase)
	}
	return &t, nil
}

// lengths are the groups of lengths in px, with their CSS prefix and Go
// prefix.
func (t *Tokens) lengths() []struct {
	css, goName string
	m           map[string]float64
	unit        string
} {
	return []struct {
		css, goName string
		m           map[string]float64
		unit        string
	}{
		{"radius", "Radius", t.Radius, "px"},
		{"size", "Size", t.Size, "px"},
		{"blur", "Blur", t.Blur, "px"},
		{"text", "Text", t.Text, "px"},
	}
}

// CSS returns the stylesheet of the tokens: light values on :root, dark ones
// with prefers-color-scheme or data-theme="dark", which data-theme="light"
// overrides.
func (t *Tokens) CSS() []byte {
	var b bytes.Buffer
	b.WriteString("/* Code generated from tokens/tokens.json by go generate ./theme. DO NOT EDIT. */\n\n")
	b.WriteString(":root {\n  color-scheme: light dark;\n")
	for _, name := range sorted(t.Color) {
		fmt.Fprintf(&b, "  --%s: %s;\n", name, t.Color[name].Light)
	}
	for _, g := range t.lengths() {
		for _, name := range sorted(g.m) {
			fmt.Fprintf(&b, "  --%s-%s: %s%s;\n", g.css, name, num(g.m[name]), g.unit)
		}
	}
	for _, name := range sorted(t.Font) {
		fmt.Fprintf(&b, "  --font-%s: %s;\n", name, t.Font[name])
	}
	m := t.Motion
	for _, name := range sorted(m.Duration) {
		fmt.Fprintf(&b, "  --dur-%s: %sms;\n", name, num(m.Duration[name]))
	}
	for _, name := range sorted(m.Ease) {
		fmt.Fprintf(&b, "  --ease-%s: %s;\n", name, m.Ease[name])
	}
	for _, name := range sorted(m.Distance) {
		fmt.Fprintf(&b, "  --m-%s: %spx;\n", name, num(m.Distance[name]))
	}
	for _, name := range sorted(m.Scale) {
		fmt.Fprintf(&b, "  --m-%s: %s;\n", name, num(m.Scale[name]))
	}
	b.WriteString("}\n\n")
	dark := func(indent string) {
		for _, name := range sorted(t.Color) {
			fmt.Fprintf(&b, "%s  --%s: %s;\n", indent, name, t.Color[name].Dark)
		}
	}
	b.WriteString("@media (prefers-color-scheme: dark) {\n  :root:not([data-theme=\"light\"]) {\n")
	dark("  ")
	b.WriteString("  }\n}\n\n:root[data-theme=\"dark\"] {\n  color-scheme: dark;\n")
	dark("")
	b.WriteString("}\n\n:root[data-theme=\"light\"] {\n  color-scheme: light;\n}\n\n")
	// Reduced motion changes only the tokens: data-motion="reduce" asks
	// for it, and prefers-reduced-motion unless data-motion="full".
	b.WriteString("/* Reduced motion: nothing travels or scales, nothing lasts long. */\n:root[data-motion=\"reduce\"] {\n")
	t.reduced(&b, "  ")
	b.WriteString("}\n\n@media (prefers-reduced-motion: reduce) {\n  :root:not([data-motion=\"full\"]) {\n")
	t.reduced(&b, "    ")
	b.WriteString("  }\n}\n")
	return b.Bytes()
}

// reduced writes the motion tokens that reduced motion changes.
func (t *Tokens) reduced(b *bytes.Buffer, indent string) {
	m := t.Motion
	for _, name := range sorted(m.Duration) {
		if d := m.Duration[name]; d > m.Reduce.DurationMax {
			fmt.Fprintf(b, "%s--dur-%s: %sms;\n", indent, name, num(m.Reduce.DurationMax))
		}
	}
	if _, ok := m.Ease["spring"]; ok {
		fmt.Fprintf(b, "%s--ease-spring: var(--ease-%s);\n", indent, m.Reduce.SpringEase)
	}
	for _, name := range sorted(m.Distance) {
		fmt.Fprintf(b, "%s--m-%s: 0px;\n", indent, name)
	}
	for _, name := range sorted(m.Scale) {
		fmt.Fprintf(b, "%s--m-%s: 1;\n", indent, name)
	}
}

// Go returns the source of package pkg with the tokens as constants: colors
// as <Name>Light and <Name>Dark, lengths as <Group><Name> in px (durations
// in ms), fonts as Font<Name>.
func (t *Tokens) Go(pkg string) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated from tokens/tokens.json by go generate ./theme. DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "package %s\n\n", pkg)
	b.WriteString("// Colors, as CSS values, in light and dark mode.\nconst (\n")
	for _, name := range sorted(t.Color) {
		c := t.Color[name]
		fmt.Fprintf(&b, "%sLight = %s\n%sDark = %s\n", camel(name), strconv.Quote(c.Light), camel(name), strconv.Quote(c.Dark))
	}
	b.WriteString(")\n\n")
	for _, g := range t.lengths() {
		fmt.Fprintf(&b, "// %s tokens, in %s.\nconst (\n", g.goName, g.unit)
		for _, name := range sorted(g.m) {
			fmt.Fprintf(&b, "%s%s = %s\n", g.goName, camel(name), num(g.m[name]))
		}
		b.WriteString(")\n\n")
	}
	b.WriteString("// Font families, as CSS values.\nconst (\n")
	for _, name := range sorted(t.Font) {
		fmt.Fprintf(&b, "Font%s = %s\n", camel(name), strconv.Quote(t.Font[name]))
	}
	b.WriteString(")\n\n")
	m := t.Motion
	b.WriteString("// Motion durations, in ms.\nconst (\n")
	for _, name := range sorted(m.Duration) {
		fmt.Fprintf(&b, "Duration%s = %s\n", camel(name), num(m.Duration[name]))
	}
	b.WriteString(")\n\n// Easing curves, as CSS values; EaseSpring samples the spring.\nconst (\n")
	for _, name := range sorted(m.Ease) {
		fmt.Fprintf(&b, "Ease%s = %s\n", camel(name), strconv.Quote(m.Ease[name]))
	}
	fmt.Fprintf(&b, ")\n\n// The spring, for a native UI: its response in seconds and damping ratio.\nconst (\nSpringResponse = %s\nSpringDamping = %s\n)\n\n", num(m.Spring.Response), num(m.Spring.Damping))
	b.WriteString("// How far things move, in px, and how they scale.\nconst (\n")
	for _, name := range sorted(m.Distance) {
		fmt.Fprintf(&b, "Motion%s = %s\n", camel(name), num(m.Distance[name]))
	}
	for _, name := range sorted(m.Scale) {
		fmt.Fprintf(&b, "Scale%s = %s\n", camel(name), num(m.Scale[name]))
	}
	fmt.Fprintf(&b, ")\n\n// ReducedDurationMax caps durations under reduced motion, in ms, which\n// also moves nothing and scales nothing.\nconst ReducedDurationMax = %s\n", num(m.Reduce.DurationMax))
	return format.Source(b.Bytes())
}

func sorted[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// camel turns "rim-hi" into "RimHi" and "bg2" into "Bg2".
func camel(s string) string {
	var b strings.Builder
	for _, part := range strings.Split(s, "-") {
		if part == "" {
			continue
		}
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}
