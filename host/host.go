// Package host is what Versta does for a kernel whatever the kernel: it
// keeps sessions and what happened in them, the settings, the folders' git
// state and worktrees, and so on. Nothing in it talks to a model.
package host

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"

	"github.com/shqingda/versta/host/mcp"
	"github.com/shqingda/versta/host/skills"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// Host holds what outlives a kernel's turns. A kernel embeds one and fills
// in the functions.
type Host struct {
	Store       *store.Store
	WorktreeDir string // directory holding session git worktrees; TempDir when empty
	Skills      skills.Loader
	MCP         *mcp.Hub // nil without MCP
	// FillTools adds to the tools of a folder what only the kernel knows:
	// its agents and formatters.
	FillTools func(cwd string, out *proto.MCPList)
	// Runner starts the sessions of automations.
	Runner Runner
	// Running tells whether a session has a turn under way.
	Running func(sessionID string) bool

	taskSessions sync.Map // session ID → running automation
	installing   sync.Map // session ID → *Install of its new worktree
	subMu        sync.Mutex
	subs         map[int]func(proto.Event)
	nextS        int
	wg           sync.WaitGroup // the automations' scheduler
}

// Session reads a session, or says there is none.
func (h *Host) Session(ctx context.Context, id string) (store.Session, error) {
	x, err := h.Store.GetSession(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return x, proto.Errorf("not_found", "no session %s", id)
	}
	return x, err
}

// SessionProto is a session as clients see it, its worktree included.
func (h *Host) SessionProto(ctx context.Context, x store.Session) proto.Session {
	s := proto.Session{Empty: x.Empty, ID: x.ID, Engine: x.Engine, Title: x.Title, Cwd: x.Cwd, Account: x.Account, Model: x.Model,
		Effort: x.Effort, Mode: x.Mode, Agent: x.Agent, ParentID: x.ParentID, Created: x.Created, Updated: x.Updated, Pinned: x.Pinned, Archived: x.Archived, Mark: x.Mark,
		SnoozedUntil: x.SnoozedUntil, ResumeAt: x.ResumeAt}
	if repo, ok := h.WorktreeRepo(ctx, x.ID); ok {
		s.Worktree = true
		s.Repo = repo
		s.WorktreeBase = h.worktreeBase(ctx, x.ID)
	}
	return s
}

// Flag pins, archives or marks a session, as the sidebar shows it.
func (h *Host) Flag(ctx context.Context, f proto.SessionFlag) (proto.Session, error) {
	x, err := h.Session(ctx, f.SessionID)
	if err != nil {
		return proto.Session{}, err
	}
	if f.Pinned != nil {
		x.Pinned = *f.Pinned
	}
	if f.Archived != nil {
		x.Archived = *f.Archived
	}
	if f.Mark != nil {
		if *f.Mark != "" && *f.Mark != "unread" && *f.Mark != "fail" {
			return proto.Session{}, proto.Errorf("bad_request", "unknown mark %q", *f.Mark)
		}
		x.Mark = *f.Mark
	}
	if err := h.Store.SetFlags(ctx, x); err != nil {
		return proto.Session{}, err
	}
	if f.Snooze != nil || f.Resume != nil {
		if err := h.Store.SetLater(ctx, x.ID, f.Snooze, f.Resume); err != nil {
			return proto.Session{}, err
		}
		if x, err = h.Session(ctx, x.ID); err != nil {
			return proto.Session{}, err
		}
	}
	s := h.SessionProto(ctx, x)
	return s, h.Record(ctx, s.ID, proto.EventSession, s)
}

// SetDraft keeps what the user is writing to a session.
func (h *Host) SetDraft(ctx context.Context, d proto.DraftSet) error {
	if _, err := h.Session(ctx, d.SessionID); err != nil {
		return err
	}
	key, data := store.DraftKey(d.SessionID), []byte(d.Text)
	if d.Images != nil {
		key, data = store.DraftImagesKey(d.SessionID), nil
		if len(*d.Images) > 0 {
			var err error
			data, err = json.Marshal(*d.Images)
			if err != nil {
				return err
			}
		}
	}
	if d.Images != nil {
		return h.Store.SaveDraft(ctx, key, data, d.Expected)
	}
	return h.Store.WriteDraft(ctx, key, data, d.Expected, d.WriteID)
}

func (h *Host) DraftImages(ctx context.Context, id string) ([]proto.Image, error) {
	data, err := h.Store.Setting(ctx, store.DraftImagesKey(id))
	if err != nil || data == nil {
		return nil, err
	}
	var images []proto.Image
	err = json.Unmarshal(data, &images)
	return images, err
}

// Draft is what the user was writing to a session.
func (h *Host) Draft(ctx context.Context, sessionID string) string {
	d, err := h.Store.Setting(ctx, store.DraftKey(sessionID))
	if err != nil {
		return ""
	}
	return string(d)
}

// NewID makes an ID for a session, an approval or an automation.
func NewID() string {
	b := make([]byte, 12)
	rand.Read(b)
	return hex.EncodeToString(b)
}
