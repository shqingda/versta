package ogma

import (
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestFallbackModelsAlwaysDisabled(t *testing.T) {
	accounts := []proto.Account{{ID: "p", Model: "m"}, {ID: "p/work", Model: "p/m"}, {ID: "r", Model: "r/x"}}
	for _, enabled := range []bool{true, false} {
		p := proto.Settings{Fallback: enabled, Account: "p"}
		got := fallbackModels(p, accounts)
		if got == nil || len(got) != 0 {
			t.Fatalf("fallback=%v: want explicit empty array (zero auto-switch), got %#v", enabled, got)
		}
	}
}
