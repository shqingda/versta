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

// Settings list steering only for an agent the kernel steers.
func TestEngineCapabilitiesSteer(t *testing.T) {
	for _, id := range []string{"codex", "grok", "pi", "opencode", "claude", "acp:x"} {
		has := false
		for _, c := range engineCapabilities(id) {
			has = has || c == "steer"
		}
		if has != (id == "codex" || id == "grok") {
			t.Errorf("%s lists steer: %v", id, has)
		}
	}
}
