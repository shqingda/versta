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

func TestHighlightTerminal(t *testing.T) {
	cmd := `if go test --count=1 ./view; then echo "ok"; fi`
	cmdToks := highlightCommand(cmd)
	if len(cmdToks) == 0 {
		t.Fatal("expected shell command tokens")
	}
	var rebuilt strings.Builder
	for _, tok := range cmdToks {
		rebuilt.WriteString(tok.T)
	}
	if rebuilt.String() != cmd {
		t.Fatalf("command tokens %q != %q", rebuilt.String(), cmd)
	}

	out := "ok  github.com/shqingda/versta/view 0.42s\nFAIL view/app.go:12 \"boom\" --verbose"
	outToks := highlightOutput(out)
	if len(outToks) != 2 {
		t.Fatalf("expected 2 output token lines, got %d", len(outToks))
	}
	if outToks[0][0].K != "f" || outToks[0][0].T != "ok" {
		t.Errorf("line 0 first tok = %+v, want f:ok", outToks[0][0])
	}
	if outToks[1][0].K != "k" || outToks[1][0].T != "FAIL" {
		t.Errorf("line 1 first tok = %+v, want k:FAIL", outToks[1][0])
	}
	if highlightOutput("plain line without markers") != nil {
		t.Error("expected nil for plain output without markers")
	}
}
