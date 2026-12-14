package ogma

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// ImportNativeThread imports a read-only native thread from an external CLI
// into Versta as a new session bound to (Engine, RemoteID). If a session with
// the same (Engine, RemoteID) already exists, it returns that session with
// duplicate=true and never creates a duplicate copy.
func (s *Server) ImportNativeThread(ctx context.Context, detail NativeThreadDetail, targetCwd string) (proto.Session, bool, error) {
	if detail.Thread.Engine == "" || detail.Thread.ID == "" {
		return proto.Session{}, false, errors.New("missing engine or native thread ID")
	}
	if existing, err := s.opts.Store.FindSessionByRemoteID(ctx, detail.Thread.Engine, detail.Thread.ID); err == nil {
		return s.host.SessionProto(ctx, existing), true, nil
	} else if !errors.Is(err, store.ErrNotFound) {
		return proto.Session{}, false, err
	}
	cwd := targetCwd
	if cwd == "" {
		cwd = detail.Thread.Cwd
	}
	if cwd == "" {
		return proto.Session{}, false, errors.New("missing target working directory")
	}
	id := host.NewID()
	title := strings.TrimSpace(detail.Thread.Title)
	if title == "" {
		title = detail.Thread.Engine + " · " + detail.Thread.ID
	}
	b := store.Backup{
		Format: store.BackupFormat,
		Title:  title,
	}
	var history strings.Builder
	for _, m := range detail.Messages {
		role := proto.Assistant
		if strings.EqualFold(m.Role, "user") {
			role = proto.User
		}
		raw, err := json.Marshal(proto.Text(role, m.Text))
		if err != nil {
			return proto.Session{}, false, err
		}
		at := time.UnixMilli(m.At)
		if m.At <= 0 {
			at = time.Now()
		}
		b.Events = append(b.Events, store.Event{Type: store.MessageEvent, Data: raw, At: at})
		fmt.Fprintf(&history, "%s: %s\n", role, m.Text)
	}
	seed := []rune(history.String())
	b.HistorySeed = string(seed[max(0, len(seed)-32000):])
	if err := s.opts.Store.Restore(ctx, id, cwd, b); err != nil {
		return proto.Session{}, false, err
	}
	if err := s.opts.Store.SetRemoteID(ctx, id, detail.Thread.ID); err != nil {
		return proto.Session{}, false, err
	}
	// Bind engine on the newly created session record.
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return proto.Session{}, false, err
	}
	x.Engine = detail.Thread.Engine
	x.RemoteID = detail.Thread.ID
	if err := s.opts.Store.SetEngine(ctx, id, detail.Thread.Engine); err != nil {
		return proto.Session{}, false, err
	}
	return s.host.SessionProto(ctx, x), false, nil
}
