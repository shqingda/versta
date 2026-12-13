package view

import (
	"reflect"
	"strings"
	"testing"
)

func TestFindLines(t *testing.T) {
	lines := []string{"func Sub(a, b int) int {", "\treturn a - b // 😀 sub", "subtract 减法", "a.b axb"}
	for _, c := range []struct {
		query                string
		matchCase, word, pat bool
		want                 []FileMatch
	}{
		{query: "sub", want: []FileMatch{{0, 5, 8}, {1, 20, 23}, {2, 0, 3}}},
		{query: "sub", matchCase: true, want: []FileMatch{{1, 20, 23}, {2, 0, 3}}},
		{query: "sub", word: true, want: []FileMatch{{0, 5, 8}, {1, 20, 23}}},
		{query: "减法", want: []FileMatch{{2, 9, 11}}},
		{query: "a.b", want: []FileMatch{{3, 0, 3}}},
		{query: "a.b", pat: true, want: []FileMatch{{3, 0, 3}, {3, 4, 7}}},
		{query: "z*", pat: true, want: []FileMatch{}},
		{query: "", want: []FileMatch{}},
	} {
		if got := findLines(lines, c.query, c.matchCase, c.word, c.pat); !reflect.DeepEqual(got.Matches, c.want) || got.Bad || got.More {
			t.Errorf("%+v: %+v", c, got)
		}
	}
	if !findLines(lines, "(", false, false, true).Bad {
		t.Error("a broken pattern should be reported")
	}
	if got := findLines([]string{strings.Repeat("a", maxFileMatches+1)}, "a", false, false, false); !got.More || len(got.Matches) != maxFileMatches {
		t.Error("the search should stop at the limit")
	}
}
