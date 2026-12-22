package ogma

import (
	"context"

	"github.com/shqingda/versta/proto"
)

// opencode runs one turn against OpenCode's `opencode acp` interface (supporting
// both ACP v1 and ACP v2).
func (t *externalTurn) opencode(ctx context.Context, text string, images []proto.Image) error {
	return t.runACPCompat(ctx, "OpenCode", []string{"acp"}, text, images)
}
