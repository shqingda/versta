package host

import (
	"context"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// lateResume is how long after its time a session still goes on by itself,
// as when the machine slept.
const lateResume = 24 * time.Hour

// resumeDue goes on with the sessions whose time has come. Each goes once:
// one that fails again waits for the user.
func (h *Host) resumeDue(ctx context.Context, now time.Time) {
	due, err := h.Store.ResumesDue(ctx, now)
	if err != nil || h.Runner == nil {
		return
	}
	for id, at := range due {
		claimed, err := h.Store.ClaimResume(ctx, id, at)
		if err != nil || !claimed {
			continue
		}
		h.sessionChanged(ctx, id)
		if now.Sub(at) > lateResume || h.Running != nil && h.Running(id) {
			continue
		}
		if x, err := h.Session(ctx, id); err != nil || x.Archived {
			continue
		}
		_, _ = h.Runner.Prompt(ctx, proto.Prompt{SessionID: id, Text: locales.ContinuePrompt()}, "")
	}
}

// PendingResumes is how many sessions go on by themselves later, for which
// the background stays.
func (h *Host) PendingResumes(ctx context.Context) int {
	n, _ := h.Store.PendingResumes(ctx)
	return n
}

// stirred takes back what a session was put off to, as a turn starts in it.
func (h *Host) stirred(ctx context.Context, e store.Event) {
	if e.Type != proto.EventTurnStart {
		return
	}
	ctx = context.WithoutCancel(ctx)
	if ok, err := h.Store.ClearLater(ctx, e.SessionID); err == nil && ok {
		h.sessionChanged(ctx, e.SessionID)
	}
}

func (h *Host) sessionChanged(ctx context.Context, id string) {
	if x, err := h.Session(ctx, id); err == nil {
		_ = h.Record(ctx, id, proto.EventSession, h.SessionProto(ctx, x))
	}
}
