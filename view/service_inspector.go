package view

import (
	"context"
	"path/filepath"

	"github.com/shqingda/versta/proto"
)

// 右侧面板：标签、文件树和浏览器。

// ShowInspector opens the inspector beside the session on scope
// ("session" or "uncommitted"; "" for uncommitted in a git folder, else
// session), or shuts it.
func (v *Versta) ShowInspector(open bool, scope string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if open && scope != "" {
			v.s.front(TabChanges)
		}
		return v.s.showInspector(open, scope)
	})
}

func (v *Versta) MaximizeInspector(full bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.maximized = full && v.s.insp.open
		return nil, nil
	})
}

// DownloadPath is where a download named name goes: the chosen folder,
// numbered when a file has that name. The app's download listener asks it.
func (v *Versta) DownloadPath(name string) string {
	var dir string
	v.s.call(func() {
		if set := v.s.c.Settings; set != nil {
			dir = set.BrowserDownloads
		}
	})
	return freePath(downloadsDir(dir), name)
}

// BrowserMenu shows the browser's menu at a place in the window, in fractions
// of its size, and does what is picked.
func (v *Versta) BrowserMenu(ctx context.Context, x, y float64) error {
	b, ok := v.s.host.(Browsing)
	if !ok {
		return errNoRequest
	}
	switch pick, err := b.BrowserMenu(ctx, x, y); {
	case err != nil:
		return err
	case pick == "settings":
		return v.openSettingsPane("browser")
	case pick == "clear":
		return v.ClearBrowsing()
	}
	return nil
}

// ShowInspectorTab puts the inspector's tab ("changes", "files",
// "terminal", "browser" or "new") in front, opening the inspector.
func (v *Versta) ShowInspectorTab(tab string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.panelRoot(); tab == TabFiles && v.s.insp.tab == TabNew {
			v.s.insp.picked = "" // from an empty tab, the folder and not the file last seen
		}
		return v.s.showTab(tab)
	})
}

// OpenTreeFolder opens or shuts a folder of the files tab (relative to the
// session's folder).
func (v *Versta) OpenTreeFolder(path string, open bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.filesDirty = true
		return nil, v.s.openTreeFolder(path, open)
	})
}

// PickFile shows a file of the files tab; "" shows none.
func (v *Versta) PickFile(path string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if path == "" {
			return nil, v.s.pickFile(path)
		}
		v.s.front(TabFiles)
		if err := v.s.pickFile(path); err != nil || v.s.insp.open {
			return nil, err
		}
		return v.s.showInspector(true, v.s.insp.scope)
	})
}

// OpenFileLink shows the file a link of a reply points to, at line (0 for
// none); path is absolute or relative to the session's folder.
func (v *Versta) OpenFileLink(path string, line int) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.openFileLink(path, line) })
}

// ReloadFiles reads the files tab again.
func (v *Versta) ReloadFiles() error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.filesDirty = true
		return nil, nil
	})
}

// Browse changes the inspector's browser: "go" loads address in the tab
// in front, "new" opens a tab, "close" and "select" act on tab i.
func (v *Versta) Browse(op string, i int, address string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.browse(op, i, address) })
}

// OpenFileInEditor opens a file of the session's folder (relative to it)
// in the editor the toolbar offers.
func (v *Versta) OpenFileInEditor(path string) error {
	rel, ok := inside(path)
	if !ok {
		return errNoRequest
	}
	var dir string
	v.s.call(func() {
		if c := v.s.c.Current; c != nil {
			dir = c.Cwd
		}
	})
	if dir == "" {
		return errNoRequest
	}
	return openFolder(filepath.Join(dir, rel))
}

// FoldInspector hides the bar of tabs over a maximized pane, or shows it again.
func (v *Versta) FoldInspector(folded bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.folded = folded
		return nil, nil
	})
}
