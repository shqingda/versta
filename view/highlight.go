package view

import (
	"path/filepath"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Tok is a run of a line in one syntax color: K is the kind, "" for plain
// text, else k (keyword), s (string), n (number), c (comment), f (function
// or name being defined), t (type or builtin), a (attribute, tag or
// decorator). The colors are the code theme's.
type Tok struct {
	K string `json:"k,omitempty"`
	T string `json:"t"`
}

// maxHighlightBytes bounds the text tokenized: past it, lines are plain.
const maxHighlightBytes = 256 << 10

// kind is the color of a chroma token type.
func kind(t chroma.TokenType) string {
	switch {
	case t.InCategory(chroma.Comment):
		if t.InSubCategory(chroma.CommentPreproc) {
			return "a"
		}
		return "c"
	case t.InCategory(chroma.Keyword):
		if t == chroma.KeywordType {
			return "t"
		}
		return "k"
	case t.InSubCategory(chroma.LiteralString):
		return "s"
	case t.InSubCategory(chroma.LiteralNumber):
		return "n"
	case t == chroma.NameFunction, t == chroma.NameClass, t == chroma.NameFunctionMagic:
		return "f"
	case t == chroma.NameBuiltin, t == chroma.NameBuiltinPseudo, t == chroma.KeywordType:
		return "t"
	case t == chroma.NameTag, t == chroma.NameAttribute, t == chroma.NameDecorator, t == chroma.NameLabel:
		return "a"
	case t == chroma.Literal, t == chroma.NameConstant:
		return "n"
	}
	return ""
}

// lexer is the language of the file path, nil when it has none worth
// coloring.
func lexer(path string) chroma.Lexer {
	l := lexers.Match(filepath.Base(path))
	if l == nil || l.Config().Name == "plaintext" {
		return nil
	}
	return chroma.Coalesce(l)
}

// highlight cuts text, the whole of a file in the language of path, into
// its lines' colored runs; nil when there is no language, the text is too
// big, or it has no color at all.
func highlight(path, text string) [][]Tok {
	if text == "" || len(text) > maxHighlightBytes {
		return nil
	}
	l := lexer(path)
	if l == nil {
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	it, err := l.Tokenise(&chroma.TokeniseOptions{State: "root", EnsureLF: true}, text)
	if err != nil {
		return nil
	}
	var out [][]Tok
	var line []Tok
	colored := false
	add := func(k, s string) {
		if s == "" {
			return
		}
		if k != "" {
			colored = true
		}
		if n := len(line); n > 0 && line[n-1].K == k {
			line[n-1].T += s
			return
		}
		line = append(line, Tok{K: k, T: s})
	}
	for t := it(); t != chroma.EOF; t = it() {
		k := kind(t.Type)
		parts := strings.Split(t.Value, "\n")
		for i, p := range parts {
			if i > 0 {
				out = append(out, line)
				line = nil
			}
			add(k, p)
		}
	}
	if len(line) > 0 {
		out = append(out, line)
	}
	if !colored {
		return nil
	}
	return out
}

// colored is the runs of line i, or nil when that line is plain or its
// runs do not spell text (a lexer that changed it).
func colored(lines [][]Tok, i int, text string) []Tok {
	if i < 0 || i >= len(lines) {
		return nil
	}
	l := lines[i]
	var b strings.Builder
	plain := true
	for _, t := range l {
		b.WriteString(t.T)
		if t.K != "" {
			plain = false
		}
	}
	if plain || b.String() != text {
		return nil
	}
	return l
}
