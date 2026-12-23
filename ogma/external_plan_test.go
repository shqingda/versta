package ogma

import (
	"slices"
	"testing"
)

func TestParsePlan(t *testing.T) {
	for name, tc := range map[string]struct {
		text  string
		sure  bool
		title string
		steps []string
	}{
		"numbered": {"# Fix **it**\n\nWhy.\n\n1. Read `a.go`\n   - detail\n2. Edit it\n\n## Check\n1. Test\n", false, "Fix it", []string{"Read a.go", "Edit it"}},
		"prose":    {"The code is fine.\n\n- one\n- two\n", false, "", nil},
		"question": {"1. Which file?\n2. 改哪个？\n", false, "", nil},
		"bullets":  {"# P\n- [ ] one\n- two\n", true, "P", []string{"one", "two"}},
		"code":     {"```\n1. no\n```\n1. yes\n", false, "", []string{"yes"}},
		"whole":    {"Just rename it.", true, "", []string{"Just rename it."}},
	} {
		title, steps := parsePlan(tc.text, tc.sure)
		if title != tc.title || !slices.Equal(steps, tc.steps) {
			t.Errorf("%s: %q %q", name, title, steps)
		}
	}
}
