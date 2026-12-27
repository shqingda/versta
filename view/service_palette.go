package view

import (
	"context"
	"strings"

	"github.com/shqingda/versta/proto"
)

// 命令面板。

// ShowPalette opens ⌘K, or shuts it.
func (v *Versta) ShowPalette(open bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.pal = palette{open: open}
		if open && v.s.prefs.open {
			return v.s.showSettings(false)
		}
		return nil, nil
	})
}

// SearchPalette shows what matches query in ⌘K: sessions and commands by
// name, and messages by content.
func (v *Versta) SearchPalette(query string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if !v.s.pal.open {
			return nil, nil
		}
		v.s.pal.query = query
		if v.s.pal.list == "findfile" && v.s.c.Current != nil {
			cwd := v.s.c.Current.Cwd
			v.s.pal.files = nil
			go func() {
				files := searchProjectFiles(cwd, query, 20)
				v.s.call(func() {
					if v.s.pal.list == "findfile" && v.s.pal.query == query && v.s.c.Current != nil && v.s.c.Current.Cwd == cwd {
						v.s.pal.files = files
						v.s.dirty = true
					}
				})
			}()
			return nil, nil
		}
		if v.s.pal.list != "" {
			return nil, nil
		}
		return v.s.c.SearchScoped(strings.TrimSpace(query), v.s.filter, 0), nil
	})
}

// SearchMore loads the next page of search hits for the current palette query.
func (v *Versta) SearchMore() error {
	return v.s.act(func() ([]proto.Command, error) {
		q := strings.TrimSpace(v.s.pal.query)
		if q == "" {
			return nil, nil
		}
		return v.s.c.SearchScoped(q, v.s.filter, len(v.s.c.Hits)), nil
	})
}

// RunPalette carries out the row id of ⌘K and shuts it.
func (v *Versta) RunPalette(ctx context.Context, id string) error {
	if id == "c:backup" || id == "c:restore" {
		h, ok := v.s.host.(interface {
			BackupPath(context.Context, bool) (string, error)
		})
		if !ok {
			return errNoRequest
		}
		save := id == "c:backup"
		var p proto.BackupFile
		if err := v.s.act(func() ([]proto.Command, error) {
			if v.s.c.Current == nil {
				return nil, errNoSession
			}
			p.Cwd = v.s.c.Current.Cwd
			if save {
				p.SessionID = v.s.currentID()
			}
			v.s.pal = palette{}
			return nil, nil
		}); err != nil {
			return err
		}
		path, err := h.BackupPath(ctx, save)
		if err != nil || path == "" {
			return err
		}
		p.Path = path
		return v.s.act(func() ([]proto.Command, error) { return v.s.c.BackupFile(p), nil })
	}
	if pane, ok := strings.CutPrefix(id, "c:settings/"); ok {
		return v.openSettingsPane(pane)
	}
	if id == "c:editor" || id == "c:updates" {
		if err := v.ShowPalette(false); err != nil {
			return err
		}
		if id == "c:editor" {
			return v.OpenInEditor()
		}
		if h, ok := v.s.host.(updateChecker); ok {
			h.CheckForUpdates()
			return nil
		}
		return errNoRequest
	}
	return v.s.act(func() ([]proto.Command, error) { return v.s.runPalette(id) })
}
