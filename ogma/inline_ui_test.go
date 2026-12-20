package ogma

import (
	"strings"
	"testing"
)

func TestUIHints(t *testing.T) {
	if uiPrompt("hello") != "hello" {
		t.Fatal("unexpected hint")
	}
	for _, q := range []string{"比较这两种方案", "Interactive chart"} {
		p := uiPrompt(q)
		if !strings.HasSuffix(p, q) || !strings.Contains(p, "```loomkit") {
			t.Fatal(p)
		}
	}
}
