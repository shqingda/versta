package view

import (
	"path/filepath"
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/shqingda/versta/internal/lexers"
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
	return tokenLines(lexer(path), text)
}

// HighlightCode is the colored runs of a code block's lines, in the language
// a reply names it by; none when it is not known or has no color.
func (v *Versta) HighlightCode(lang, text string) [][]Tok {
	l := lexers.Get(strings.ToLower(lang))
	if l == nil || l.Config().Name == "plaintext" || len(text) > maxHighlightBytes {
		return nil
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	hl := tokenLines(chroma.Coalesce(l), strings.Join(lines, "\n"))
	if hl == nil {
		return nil
	}
	out := make([][]Tok, len(lines))
	for i, s := range lines {
		if out[i] = colored(hl, i, s); out[i] == nil {
			out[i] = []Tok{{T: s}}
		}
	}
	return out
}

func tokenLines(l chroma.Lexer, text string) [][]Tok {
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

// highlightCommand tokenizes a shell command line using chroma's shell lexer.
func highlightCommand(cmd string) []Tok {
	if cmd == "" || strings.Contains(cmd, "\n") {
		return nil
	}
	lines := highlight("cmd.sh", cmd)
	return colored(lines, 0, cmd)
}

// highlightOutput tokenizes terminal output lines into the same tk-* classes
// used by code themes: status markers (PASS/ok/FAIL/ERROR), diff headers,
// and quoted/path spans. Returns nil when no line has color.
func highlightOutput(text string) [][]Tok {
	if text == "" || len(text) > maxHighlightBytes {
		return nil
	}
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([][]Tok, len(raw))
	anyColored := false
	for i, line := range raw {
		toks := tokenizeTerminalLine(line)
		if len(toks) > 0 {
			out[i] = toks
			anyColored = true
		}
	}
	if !anyColored {
		return nil
	}
	return out
}

func tokenizeTerminalLine(line string) []Tok {
	if line == "" {
		return nil
	}
	trimmed := strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(line, "@@ ") && strings.Contains(line[3:], " @@"):
		return []Tok{{K: "a", T: line}}
	case strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "//"):
		return []Tok{{K: "c", T: line}}
	}
	var toks []Tok
	colored := false
	add := func(k, s string) {
		if s == "" {
			return
		}
		if k != "" {
			colored = true
		}
		if n := len(toks); n > 0 && toks[n-1].K == k {
			toks[n-1].T += s
			return
		}
		toks = append(toks, Tok{K: k, T: s})
	}
	i := 0
	for i < len(line) {
		ch := line[i]
		if ch == '"' || ch == '\'' {
			j := i + 1
			for j < len(line) && line[j] != ch {
				if line[j] == '\\' && j+1 < len(line) {
					j += 2
					continue
				}
				j++
			}
			if j < len(line) {
				add("s", line[i:j+1])
				i = j + 1
				continue
			}
		}
		if ch == ' ' || ch == '\t' {
			j := i + 1
			for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
				j++
			}
			add("", line[i:j])
			i = j
			continue
		}
		j := i + 1
		for j < len(line) && line[j] != ' ' && line[j] != '\t' && line[j] != '"' && line[j] != '\'' {
			j++
		}
		word := line[i:j]
		add(terminalWordKind(word), word)
		i = j
	}
	if !colored {
		return nil
	}
	return toks
}

func terminalWordKind(w string) string {
	clean := strings.TrimRight(w, ":,;.")
	switch clean {
	case "FAIL", "FAILED", "ERROR", "Error", "error", "panic", "FATAL":
		return "k"
	case "PASS", "PASSED", "OK", "ok", "✓", "✔":
		return "f"
	case "WARN", "WARNING", "SKIP", "SKIPPED":
		return "a"
	}
	if strings.HasPrefix(w, "--") && len(w) > 2 {
		return "t"
	}
	if strings.Contains(w, ":") && (strings.Contains(w, "/") || strings.Contains(w, ".go:") || strings.Contains(w, ".ts:") || strings.Contains(w, ".tsx:")) {
		return "a"
	}
	if isNumberToken(clean) {
		return "n"
	}
	return ""
}

func isNumberToken(s string) bool {
	if s == "" {
		return false
	}
	s = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(s, "ms"), "s"), "%")
	if s == "" {
		return false
	}
	digits := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= '0' && c <= '9' {
			digits++
		} else if c != '.' {
			return false
		}
	}
	return digits > 0
}
