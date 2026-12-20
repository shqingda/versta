package view

import (
	"encoding/base64"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// contextLines is how many kept lines a hunk shows around its changes.
const contextLines = 3

// maxDiffLines bounds the lines a diff in the transcript shows.
const maxDiffLines = 400

// maxLineChars bounds the text shown of a line, as of minified code.
const maxLineChars = 2000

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
	line := func(kind string, old, new int, text string, hl [][]Tok, i int) DiffLine {
		if len(text) > maxLineChars {
			return DiffLine{Kind: kind, Old: old, New: new, Text: string(trimRune([]byte(text[:maxLineChars]))) + "…"}
		}
		return DiffLine{Kind: kind, Old: old, New: new, Text: text, Toks: colored(hl, i, text)}
	}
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
				hk.Lines = append(hk.Lines, line("add", 0, e.b+1+off, b[e.b], hb, e.b))
			case '-':
				hk.Lines = append(hk.Lines, line("del", e.a+1+off, 0, a[e.a], ha, e.a))
			default:
				hk.Lines = append(hk.Lines, line("ctx", e.a+1+off, e.b+1+off, b[e.b], hb, e.b))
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

// SVG is always an image resource, never markup in the host document.
func svgData(s string) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(s))
}

func imagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico":
		return true
	}
	return false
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
	d.OldImage, d.NewImage = c.OldImage, c.NewImage
	if !c.Binary && !c.Large && strings.EqualFold(filepath.Ext(c.Path), ".svg") {
		if c.Before != nil {
			d.OldImage = svgData(before)
		}
		if c.After != nil {
			d.NewImage = svgData(after)
		}
	}
	if ext := strings.ToLower(filepath.Ext(c.Path)); !c.Binary && !c.Large && (ext == ".html" || ext == ".htm") {
		d.OldHTML, d.NewHTML = c.Before, c.After
	}
	switch {
	case c.Binary:
		d.Note = locales.DiffBinary()
	case c.Large:
		d.Note = locales.DiffLarge()
	}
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
