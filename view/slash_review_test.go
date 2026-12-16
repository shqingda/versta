package view

import (
	"testing"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Codex reviews by its own review/start; other agents are asked in words.
func TestReviewPromptPerAgent(t *testing.T) {
	if got := reviewPrompt(&proto.Session{Engine: "codex"}); got != "/review" {
		t.Errorf("codex: %q", got)
	}
	for _, x := range []*proto.Session{nil, {}, {Engine: "grok"}} {
		if got := reviewPrompt(x); got != locales.ReviewPrompt() {
			t.Errorf("%+v: %q", x, got)
		}
	}
}
