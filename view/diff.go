package view

import (
	"strings"

	"github.com/shqingda/versta/proto"
)

// contextLines is how many kept lines a hunk shows around its changes.
const contextLines = 3

// maxDiffLines bounds the lines a diff in the transcript shows.
const maxDiffLines = 400

// splitLines cuts text into lines without their line endings.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// textDiff is the change from before to after of the file path, whose
// first line is line first of the file, cut into hunks.
func textDiff(path, before, after string, first int) *FileDiff {
	a, b := splitLines(before), splitLines(after)
	edits, _ := myers(a, b)
	d := &FileDiff{Path: path, Operation: "modify", Hunks: []Hunk{}}
	switch {
	case before == "" && after != "":
		d.Operation = "add"
	case before != "" && after == "":
		d.Operation = "delete"
	}
	off := first - 1
	shown := 0
	ha, hb := highlight(path, before), highlight(path, after)
	for _, h := range hunks(edits, contextLines) {
		hk := Hunk{Lines: make([]DiffLine, 0, len(h.edits))}
		h.oldStart += off
		h.newStart += off
		hk.Header = h.head()
		for _, e := range h.edits {
			if shown >= maxDiffLines {
				d.Truncated++
				continue
			}
			shown++
			switch e.op {
			case '+':
				hk.Lines = append(hk.Lines, DiffLine{Kind: "add", New: e.b + 1 + off, Text: b[e.b], Toks: colored(hb, e.b, b[e.b])})
			case '-':
				hk.Lines = append(hk.Lines, DiffLine{Kind: "del", Old: e.a + 1 + off, Text: a[e.a], Toks: colored(ha, e.a, a[e.a])})
			default:
				hk.Lines = append(hk.Lines, DiffLine{Kind: "ctx", Old: e.a + 1 + off, New: e.b + 1 + off, Text: b[e.b], Toks: colored(hb, e.b, b[e.b])})
			}
		}
		if len(hk.Lines) > 0 {
			d.Hunks = append(d.Hunks, hk)
		}
	}
	for _, e := range edits {
		switch e.op {
		case '+':
			d.Added++
		case '-':
			d.Removed++
		}
	}
	return d
}

// changeDiff is a file's change as the kernel recorded it, before and
// after, nil meaning the file was absent.
func changeDiff(c proto.ChangeDiff) *FileDiff {
	var before, after string
	if c.Before != nil {
		before = *c.Before
	}
	if c.After != nil {
		after = *c.After
	}
	d := textDiff(c.Path, before, after, 1)
	switch {
	case c.Before == nil:
		d.Operation = "add"
	case c.After == nil:
		d.Operation = "delete"
	default:
		d.Operation = "modify"
	}
	return d
}
