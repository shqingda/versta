package ogma

import "testing"

// The capability matrix claims steering only for an engine whose running
// turn the kernel can steer: Codex (turn/steer). The others queue.
func TestSteerClaimedOnlyForCodex(t *testing.T) {
	for _, m := range ExternalCapabilityMatrices() {
		native := m.Capabilities["steer"] == CapNative
		if native != (m.Engine == "codex") || (m.Engine != "codex" && m.Capabilities["steer"] != CapUnavailable) {
			t.Errorf("%s: steer is %q", m.Engine, m.Capabilities["steer"])
		}
	}
}
