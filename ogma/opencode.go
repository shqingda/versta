package ogma

import (
	"context"
	"slices"

	"github.com/shqingda/versta/proto"
)

// opencode runs one turn against `opencode acp`.
func (t *externalTurn) opencode(ctx context.Context, text string, images []proto.Image) error {
	return t.runACP(ctx, "OpenCode", acpCommand(t.agent), text, images)
}

// acpCommand has the agent speak ACP, with the user's own arguments.
func acpCommand(a proto.ExternalAgent) []string {
	args := slices.Clone(a.Args)
	if !slices.Contains(args, "acp") {
		args = append(args, "acp")
	}
	return args
}
