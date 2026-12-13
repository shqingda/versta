package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func (h *Host) backup(ctx context.Context, p proto.BackupFile) error {
	if h.Running != nil && h.Running(p.SessionID) {
		return proto.Errorf("busy", "wait for the running turn to end")
	}
	x, err := h.Session(ctx, p.SessionID)
	if err != nil {
		return err
	}
	b := store.Backup{Format: store.BackupFormat, Title: x.Title}
	if b.Events, err = h.Store.Events(ctx, x.ID, 0, 0); err != nil {
		return err
	}
	if b.Images, err = h.DraftImages(ctx, x.ID); err != nil {
		return err
	}
	if b.Queue, err = h.Store.PendingPrompts(ctx, x.ID); err != nil {
		return err
	}
	draft, err := h.Store.Setting(ctx, store.DraftKey(x.ID))
	if err != nil {
		return err
	}
	b.Draft = string(draft)
	f, err := os.CreateTemp(filepath.Dir(p.Path), ".versta-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(b)
	closed := f.Close()
	if err != nil {
		return err
	}
	if closed != nil {
		return closed
	}
	return os.Rename(f.Name(), p.Path)
}

func (h *Host) restore(ctx context.Context, p proto.BackupFile) (proto.Session, error) {
	var b store.Backup
	data, err := os.ReadFile(p.Path)
	if err != nil {
		return proto.Session{}, err
	}
	if err = json.Unmarshal(data, &b); err != nil {
		return proto.Session{}, err
	}
	id := NewID()
	if err = h.Store.Restore(ctx, id, p.Cwd, b); err != nil {
		return proto.Session{}, err
	}
	x, err := h.Session(ctx, id)
	if err != nil {
		return proto.Session{}, err
	}
	return h.SessionProto(ctx, x), nil
}
