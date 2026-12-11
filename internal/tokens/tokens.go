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
	Color    map[string]Themed  `json:"color"`
	Radius   map[string]float64 `json:"radius"`
	Size     map[string]float64 `json:"size"`
	Blur     map[string]float64 `json:"blur"`
	Text     map[string]float64 `json:"text"`
	Font     map[string]string  `json:"font"`
	Duration map[string]float64 `json:"duration"`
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
		{"duration", "Duration", t.Duration, "ms"},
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
	b.WriteString("}\n\n:root[data-theme=\"light\"] {\n  color-scheme: light;\n}\n")
	return b.Bytes()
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
	b.WriteString(")\n")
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
