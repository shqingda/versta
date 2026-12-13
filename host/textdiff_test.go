package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextDiffLeavesOutWhatIsNotText(t *testing.T) {
	text, binary, large, latin := "a\n", "a\x00b", strings.Repeat("x", maxDiffBytes+1), "caf\xe9"
	if d := TextDiff("f", nil, &text); d.Binary || d.Large || d.Before != nil || *d.After != text {
		t.Error(d)
	}
	for _, s := range []*string{&binary, &latin} {
		if d := TextDiff("f", s, &text); !d.Binary || *d.Before != "" || *d.After != "" {
			t.Error(d)
		}
	}
	if d := TextDiff("f", &large, nil); !d.Large || d.Binary || *d.Before != "" || d.After != nil {
		t.Error(d.Large, d.Binary)
	}
}

func TestCountLines(t *testing.T) {
	for text, want := range map[string]lines{"": {}, "a": {added: 1}, "a\nb\n": {added: 2}, "a\x00\n": {binary: true}, strings.Repeat("ab\n", 30000) + "c": {added: 30001}} {
		p := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := countLines(p); got != want {
			t.Errorf("%.8q: %+v, want %+v", text, got, want)
		}
	}
}
