// Package lexers is the filename matcher for the view. Chroma's upstream
// lexers package builds its entire XML registry at import, even in a daemon
// which will never render a file. Keep the engine upstream and defer that
// registry until the first highlight. See COPYING for the generated lexers.
package lexers

import (
	"archive/zip"
	_ "embed"
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
)

// Keep this file in the same lexical position as Chroma’s lexers.go.
// File order breaks ties between Go package variable initializers.
//
//go:generate python3 generate.py

//go:embed embedded.zip
var archive string

// A few native lexers read their own XML configs during package init.
var embedded = func() *zip.Reader {
	r, err := zip.NewReader(strings.NewReader(archive), int64(len(archive)))
	if err != nil {
		panic(err)
	}
	return r
}()

var native []chroma.Lexer
var registry = chroma.NewLexerRegistry()

// Register records native lexers in Go initialization order. They override
// XML entries with the same name, so they must be replayed last.
func Register(l chroma.Lexer) chroma.Lexer {
	native = append(native, l)
	return l
}

// Native tokenizers use these for nested languages and analyser setup.
func Get(name string) chroma.Lexer           { return registry.Get(name) }
func MatchMimeType(mime string) chroma.Lexer { return registry.MatchMimeType(mime) }

var load = sync.OnceFunc(func() {
	for _, f := range embedded.File {
		registry.Register(chroma.MustNewXMLLexer(embedded, f.Name))
	}
	for _, l := range native {
		registry.Register(l)
	}
	initDNS()
	initMySQL()
	initZed()
})

// Match is the only entry point used by the view.
// Trying every language's patterns takes over a millisecond, so answers are
// kept, "none" included.
func Match(filename string) chroma.Lexer {
	if l, ok := matched.Load(filename); ok {
		return l.(match).Lexer
	}
	load()
	l := registry.Match(filename)
	matched.Store(filename, match{l})
	return l
}

type match struct{ chroma.Lexer }

var matched sync.Map // file name → match
