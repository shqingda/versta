package view

import (
	"strings"
	"testing"
)

func TestHighlight(t *testing.T) {
	src := "package calc\n\n/* adds\n   two */\nfunc Add(a, b int) int { return a + 1 }\nvar s = \"x\"\n"
	hl := highlight("calc.go", src)
	lines := splitLines(src)
	if len(hl) < len(lines) {
		t.Fatalf("%d lines of runs for %d lines", len(hl), len(lines))
	}
	kinds := func(i int) string {
		var b strings.Builder
		for _, k := range colored(hl, i, lines[i]) {
			b.WriteString(k.K + ":" + k.T + "|")
		}
		return b.String()
	}
	for i, want := range map[int][]string{
		0: {"k:package"},
		3: {"c:   two */"},
		4: {"k:func", "f:Add", "t:int", "k:return", "n:1"},
		5: {"k:var", `s:"x"`},
	} {
		got := kinds(i)
		for _, w := range want {
			if !strings.Contains(got, w+"|") {
				t.Errorf("line %d: %s lacks %s", i, got, w)
			}
		}
	}
	if highlight("notes.txt", "func x") != nil || highlight("a.go", "") != nil {
		t.Error("colored plain text")
	}
	d := textDiff("calc.go", "package calc\n", "package calc\n\nfunc A() {}\n", 1)
	if l := d.Hunks[0].Lines[2]; l.Kind != "add" || len(l.Toks) == 0 || l.Toks[0].K != "k" {
		t.Errorf("diff line %+v", l)
	}
}
