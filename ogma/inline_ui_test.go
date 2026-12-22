package ogma

import (
	"strings"
	"testing"
)

func TestUIHints(t *testing.T) {
	for _, q := range []string{"hello", "比较这两种方案", "对比两个分支", "修复图表组件的交互", "compare the two parsers", "fix the calculator", "build an interactive chart"} {
		if uiPrompt(q) != q {
			t.Errorf("%q gets the hint", q)
		}
	}
	for _, q := range []string{"请用交互图表比较每人 20 元和 35 元的套餐", "用 LoomKit 展示", "answer with an interactive chart"} {
		p := uiPrompt(q)
		if !strings.HasSuffix(p, q) || !strings.Contains(p, "```loomkit") {
			t.Fatal(p)
		}
	}
}
