package view

import (
	"regexp"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// maxFileMatches bounds what a search in a file marks.
const maxFileMatches = 2000

// FileMatch is one hit in the file shown: its line, by index, and where in
// it, in UTF-16 units as the page counts them.
type FileMatch struct {
	Line  int `json:"line"`
	Start int `json:"start"`
	End   int `json:"end"`
}

// FileMatches is what a search in a file found.
type FileMatches struct {
	Matches []FileMatch `json:"matches"`
	// More is the search having stopped at maxFileMatches.
	More bool `json:"more,omitempty"`
	// Bad is the query not being a regular expression.
	Bad bool `json:"bad,omitempty"`
}

// FindInFile searches the file shown, line by line.
func (v *Versta) FindInFile(path, query string, matchCase, word, pattern bool) (FileMatches, error) {
	var lines []string
	v.s.call(func() {
		if p := v.s.insp.files; p != nil && p.File != nil && p.File.Path == path {
			lines = p.File.Lines
		}
	})
	return findLines(lines, query, matchCase, word, pattern), nil
}

func findLines(lines []string, query string, matchCase, word, pattern bool) FileMatches {
	found := FileMatches{Matches: []FileMatch{}}
	if query == "" {
		return found
	}
	if !pattern {
		query = regexp.QuoteMeta(query)
	}
	if !matchCase {
		query = "(?i)" + query
	}
	re, err := regexp.Compile(query)
	if err != nil {
		found.Bad = true
		return found
	}
	for i, l := range lines {
		for _, m := range re.FindAllStringIndex(l, -1) {
			if m[0] == m[1] || word && !wholeWord(l, m[0], m[1]) {
				continue
			}
			if len(found.Matches) == maxFileMatches {
				found.More = true
				return found
			}
			start := utf16Len(l[:m[0]])
			found.Matches = append(found.Matches, FileMatch{i, start, start + utf16Len(l[m[0]:m[1]])})
		}
	}
	return found
}

// wholeWord reports whether no word goes on past either end of l[from:to].
func wholeWord(l string, from, to int) bool {
	inWord := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	before, _ := utf8.DecodeLastRuneInString(l[:from])
	first, _ := utf8.DecodeRuneInString(l[from:])
	last, _ := utf8.DecodeLastRuneInString(l[:to])
	after, _ := utf8.DecodeRuneInString(l[to:])
	return !(inWord(before) && inWord(first)) && !(inWord(last) && inWord(after))
}

func utf16Len(s string) (n int) {
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
