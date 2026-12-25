package view

import (
	"slices"
	"strings"
	"unicode"
)

// How well a name answers what was typed, the best first.
const (
	matchExact = iota
	matchPrefix
	matchWord     // starts a word in it
	matchContains // is somewhere in it
	matchWords    // all its words are, in any order
	matchAlias    // only another name of it has them
	matchLetters  // its letters come in order, "tcd" for "t3code"
	noMatch
)

// matchRank is how well name answers q, which is trimmed and lower case.
func matchRank(q, name string) int {
	name = strings.ToLower(name)
	switch {
	case q == name:
		return matchExact
	case strings.HasPrefix(name, q):
		return matchPrefix
	}
	if strings.Contains(name, q) {
		for i := 0; ; {
			j := strings.Index(name[i:], q)
			if j < 0 {
				return matchContains
			}
			i += j
			if startsWord(name, i) {
				return matchWord
			}
			i += len(q)
		}
	}
	if words := strings.Fields(q); len(words) > 1 {
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(name, w) }) {
			return matchWords
		}
		return noMatch
	}
	if inOrder(q, name) {
		return matchLetters
	}
	return noMatch
}

// rankNames is the best rank of a thing's names; aliases find it too, after
// any name.
func rankNames(q string, names []string, aliases ...string) int {
	best := noMatch
	for _, n := range names {
		best = min(best, matchRank(q, n))
	}
	for _, a := range aliases {
		if best > matchAlias && matchRank(q, a) < matchLetters {
			best = matchAlias
		}
	}
	return best
}

// startsWord is whether a word of s begins at byte i.
func startsWord(s string, i int) bool {
	if i == 0 {
		return true
	}
	before := []rune(s[max(0, i-4):i])
	r := before[len(before)-1]
	return !unicode.IsLetter(r) && !unicode.IsDigit(r)
}

// inOrder is whether name has the letters of q in order, from the start of a
// word and close together.
func inOrder(q, name string) bool {
	want := []rune(q)
	if len(want) < 2 {
		return false
	}
	for start, r := range name {
		if r != want[0] || !startsWord(name, start) {
			continue
		}
		k, span := 0, 0
		for _, r := range name[start:] {
			span++
			if span > 3*len(want) {
				break
			}
			if r == want[k] {
				if k++; k == len(want) {
					return true
				}
			}
		}
	}
	return false
}

// ranked is a row and how well it matches.
type ranked struct {
	row  PaletteRow
	rank int
}

// bestRows puts the rows in order, those as good staying as they are. Rows
// matching by letters alone show only when nothing matches better.
func bestRows(rows []ranked, most int) []PaletteRow {
	rows = slices.DeleteFunc(rows, func(r ranked) bool { return r.rank >= noMatch })
	slices.SortStableFunc(rows, func(a, b ranked) int { return a.rank - b.rank })
	var out []PaletteRow
	for _, r := range rows {
		if len(out) == most || r.rank == matchLetters && rows[0].rank < matchLetters {
			break
		}
		out = append(out, r.row)
	}
	return out
}
