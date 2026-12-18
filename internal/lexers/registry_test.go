package lexers

import (
	"reflect"
	"sync"
	"testing"

	"github.com/alecthomas/chroma/v2"
	upstream "github.com/alecthomas/chroma/v2/lexers"
)

// Check once before any test can call Match, even with -shuffle or -count.
func TestMain(m *testing.M) {
	if len(registry.Lexers) != 0 {
		panic("Chroma registry loaded before first highlight")
	}
	m.Run()
}

func TestRegistryParity(t *testing.T) {
	// The first caller may be any of several file and diff requests.
	var wg sync.WaitGroup
	for _, path := range []string{"a.go", "a.tsx", "a.py", "a.js", "a.sql", "a.sh", "Dockerfile", "a.html", "a.go.in", "unknown.versta"} {
		wg.Go(func() {
			got, want := Match(path), upstream.Match(path)
			if (got == nil) != (want == nil) || (got != nil && got.Config().Name != want.Config().Name) {
				t.Errorf("different lexer for %s", path)
			}
		})
	}
	wg.Wait()
	got, want := registry.Lexers, upstream.GlobalLexerRegistry.Lexers
	if len(got) != len(want) {
		t.Fatalf("got %d lexers, want %d", len(got), len(want))
	}
	t.Logf("%d lexers, %d aliases", len(got), len(registry.Aliases(true)))
	for i, l := range want {
		// Match uses ordered globs, secondary globs and priorities.
		if !reflect.DeepEqual(got[i].Config(), l.Config()) {
			t.Errorf("config %d: got %+v, want %+v", i, got[i].Config(), l.Config())
		}
		for _, alias := range append([]string{l.Config().Name}, l.Config().Aliases...) {
			if actual := Get(alias); actual == nil || actual.Config().Name != upstream.Get(alias).Config().Name {
				t.Errorf("different resolution for %q", alias)
			}
		}
	}
}

func TestTokenParity(t *testing.T) {
	load()
	for i, want := range upstream.GlobalLexerRegistry.Lexers {
		src := "hello = 42\n"
		switch want.Config().Name {
		case "markdown":
			src = "---\ntitle: test\n---\n# Test\n" + "```go\npackage main\n```\n"
		case "HTML":
			src = "<script>const x = 42;</script>"
		}
		tokens := func(l chroma.Lexer) []chroma.Token {
			it, err := l.Tokenise(nil, src)
			if err != nil {
				t.Fatalf("%s: %v", l.Config().Name, err)
			}
			return it.Tokens()
		}
		if !reflect.DeepEqual(tokens(registry.Lexers[i]), tokens(want)) {
			t.Errorf("%s: different token stream", want.Config().Name)
		}
	}
}
