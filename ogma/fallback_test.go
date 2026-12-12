package ogma

import (
	"slices"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestFallbackModels(t *testing.T) {
	accounts := []proto.Account{{ID: "p", Model: "m"}, {ID: "p/work", Model: "p/m"}, {ID: "p/work", Model: "m"}, {ID: "q"}, {ID: "r", Model: "r/x"}, {ID: "s", Model: "m"}, {ID: "t", Model: "m"}, {ID: "u", Model: "m"}}
	p := proto.Settings{Fallback: true}
	if got := fallbackModels(p, accounts); !slices.Equal(got, []string{"p@work/m", "r/x", "s/m", "t/m"}) {
		t.Fatal(got)
	}
	p.Account = "p/work"
	if got := fallbackModels(p, accounts[:2]); !slices.Equal(got, []string{"p/m"}) {
		t.Fatal(got)
	}
	p.Fallback = false
	if got := fallbackModels(p, accounts); got == nil || len(got) != 0 {
		t.Fatalf("want explicit empty array, got %#v", got)
	}
}

func TestFallbackWithoutCatalogDefaults(t *testing.T) {
	accounts := []proto.Account{{ID: "a", Provider: "a"}, {ID: "a/second", Provider: "a"}, {ID: "b", Provider: "b"}}
	p := proto.Settings{Fallback: true, Account: "a", Model: "a/chosen"}
	fillAccountModels(accounts, []proto.Model{{ID: "a/first"}, {ID: "a/chosen"}, {ID: "b/only"}}, p)
	if got := fallbackModels(p, accounts); !slices.Equal(got, []string{"a@second/chosen", "b/only"}) {
		t.Fatal(got)
	}
}
