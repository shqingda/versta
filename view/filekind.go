package view

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/shqingda/versta/locales"
)

var (
	testPath = regexp.MustCompile(`(^|/)(tests?|__tests__|testdata|spec|e2e|fixtures)/|(_test|\.test|\.spec|_spec|Tests?)\.[^/.]+$|(^|/)(test_|conftest)[^/]*\.py$`)
	madePath = regexp.MustCompile(`(^|/)(dist|build|vendor|node_modules|generated|__generated__|__snapshots__)/|(_gen|\.gen|\.generated|\.pb|_pb2|_generated|\.min)\.[^/.]+$|\.(snap|map|lockb?|sum)$`)
	madeName = map[string]bool{"package-lock.json": true, "pnpm-lock.yaml": true, "npm-shrinkwrap.json": true}
)

// lineCounts splits changed lines into those of code, tests and generated
// files, by what the paths say.
type lineCounts [3]struct{ added, removed int }

func (n *lineCounts) add(file string, added, removed int) {
	kind := 0
	switch {
	case madePath.MatchString(file) || madeName[path.Base(file)]:
		kind = 2
	case testPath.MatchString(file):
		kind = 1
	}
	n[kind].added += added
	n[kind].removed += removed
}

// text has a line for each kind there is, "" when all are of one: then the
// total says it already.
func (n lineCounts) text() string {
	names := [3]string{locales.LinesCode(), locales.LinesTests(), locales.LinesGenerated()}
	var lines []string
	for i, c := range n {
		if c.added+c.removed > 0 {
			lines = append(lines, fmt.Sprintf("%s +%d −%d", names[i], c.added, c.removed))
		}
	}
	if len(lines) < 2 {
		return ""
	}
	return strings.Join(lines, "\n")
}
