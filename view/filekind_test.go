package view

import (
	"testing"

	"github.com/shqingda/versta/locales"
)

func TestLineCountsByKind(t *testing.T) {
	for kind, files := range [3][]string{
		{"main.go", "web/src/latest.ts", "docs/contest.md", "src/builder/x.ts", "src/Contests.tsx", "go.mod"},
		{"view/a_test.go", "web/src/a.test.tsx", "tests/run.py", "test_calc.py", "ogma/testdata/fixture.mjs", "AppTests.swift"},
		{"locales/catalog_gen.go", "pnpm-lock.yaml", "bun.lock", "go.sum", "dist/app.js", "api/x.pb.go", "a/__snapshots__/b.snap"},
	} {
		for _, f := range files {
			var n lineCounts
			if n.add(f, 2, 1); n[kind].added != 2 || n[kind].removed != 1 {
				t.Errorf("%s: %+v", f, n)
			}
			if n.text() != "" {
				t.Errorf("one kind needs no split: %q", n.text())
			}
		}
	}
	var n lineCounts
	n.add("a.go", 3, 1)
	n.add("a_test.go", 5, 0)
	if want := locales.LinesCode() + " +3 −1\n" + locales.LinesTests() + " +5 −0"; n.text() != want {
		t.Errorf("%q", n.text())
	}
}
