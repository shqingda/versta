package ogma

import (
	"context"
	"os/exec"
	"regexp"
	"strings"

	"github.com/shqingda/versta/proto"
)

var semverMajorRe = regexp.MustCompile(`\b(\d+)\.(\d+)\.(\d+)\b`)

// CheckOpenCodeV2 verifies that an OpenCode binary reports CLI version >= 2.0.0.
func CheckOpenCodeV2(ctx context.Context, path string) (version string, ok bool) {
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		return "", false
	}
	raw := strings.TrimSpace(string(out))
	m := semverMajorRe.FindStringSubmatch(raw)
	if len(m) < 4 {
		return raw, false
	}
	return m[0], m[1] >= "2"
}

// opencode runs one turn against OpenCode's `opencode acp` interface (supporting
// both ACP v1 and ACP v2).
func (t *externalTurn) opencode(ctx context.Context, text string, images []proto.Image) error {
	return t.runACPCompat(ctx, "OpenCode", []string{"acp"}, text, images)
}
