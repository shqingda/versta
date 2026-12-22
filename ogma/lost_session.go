package ogma

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/shqingda/acp-go/jsonrpc"
	"github.com/shqingda/versta/proto"
)

// An external agent may no longer have the session it was asked to go on
// with: its files were cleaned up, or it moved to another account. The turn
// then goes on in a new one, told what was said before.

// externalRPCError is an error an external agent answered a request with.
type externalRPCError struct {
	code    int
	message string
}

func (e *externalRPCError) Error() string { return e.message }

const rpcResourceNotFound = -32002

// lostSession tells whether err, from resuming a session, says that there is
// none. Anything else, such as being signed out, leaves the session bound.
func lostSession(err error) bool {
	if err == nil {
		return false
	}
	var rpc *externalRPCError
	if errors.As(err, &rpc) && rpc.code == rpcResourceNotFound {
		return true
	}
	var sdk *jsonrpc.Error
	if errors.As(err, &sdk) && sdk.Code == rpcResourceNotFound {
		return true
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "method not found") {
		return true // it cannot resume any
	}
	if strings.Contains(msg, "no rollout found") || strings.Contains(msg, "no conversation found") {
		return true
	}
	if !strings.Contains(msg, "session") && !strings.Contains(msg, "thread") && !strings.Contains(msg, "conversation") {
		return false
	}
	for _, gone := range []string{"not found", "does not exist", "doesn't exist", "unknown session", "no such session", "invalid session id"} {
		if strings.Contains(msg, gone) {
			return true
		}
	}
	return false
}

// startOver unbinds the session from the one the agent lost and returns the
// prompt with the conversation up to this turn before it.
func (t *externalTurn) startOver(ctx context.Context, text string) (string, error) {
	if err := t.s.opts.Store.SetRemoteID(ctx, t.x.ID, ""); err != nil {
		return "", err
	}
	t.x.RemoteID = ""
	if len(t.seed) > 0 {
		return text, nil // the prompt has it already
	}
	starts, err := t.s.opts.Store.EventsBefore(ctx, t.x.ID, math.MaxInt64, 1, proto.EventTurnStart)
	if err != nil {
		return "", err
	}
	if len(starts) == 0 {
		return text, nil
	}
	prior := t.s.externalTranscript(ctx, t.x.ID, 0, starts[0].Seq, 12000)
	if prior == "" {
		return text, nil
	}
	return fmt.Sprintf("Previous conversation context (session resumed after reset):\n%s\nCurrent request:\n%s", prior, text), nil
}
