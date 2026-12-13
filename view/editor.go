package view

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type fileDraft struct {
	base, text, id string
	conflict       bool
}

func (v *Versta) EditDocument(path, id, action, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		if s.c.Current == nil || s.c.Current.Cwd != s.insp.fileRoot {
			return nil, errNoSession
		}
		if err := s.editDocument(path, id, action, text); err != nil {
			return nil, err
		}
		if action == "save" && s.drafts[filepath.Join(s.insp.fileRoot, path)] == nil {
			return s.c.ReadWorkspace()
		}
		return nil, nil
	})
}

func (s *Store) editDocument(path, id, action, text string) error {
	i := &s.insp
	rel, ok := inside(path)
	if !ok || rel != path {
		return errNoRequest
	}
	key := filepath.Join(i.fileRoot, path)
	d := s.drafts[key]
	if action != "begin" && (d == nil || d.id != id) {
		return errNoRequest
	}
	switch action {
	case "input":
		d.text = text
		return nil
	case "discard":
		delete(s.drafts, key)
		i.files = nil
		return nil
	case "begin", "save":
	default:
		return errNoRequest
	}
	i.files = nil
	root, err := os.OpenRoot(i.fileRoot)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxFileBytes {
		return errorString(locales.FileUnreadable())
	}
	b, err := root.ReadFile(path)
	if err != nil {
		return err
	}
	disk := string(b)
	if action == "begin" {
		if d != nil || path != i.picked || !utf8.Valid(b) || strings.ContainsRune(disk, 0) {
			return errNoRequest
		}
		if s.drafts == nil {
			s.drafts = map[string]*fileDraft{}
		}
		s.drafts[key] = &fileDraft{base: disk, text: strings.ReplaceAll(disk, "\r\n", "\n"), id: host.NewID()}
		return nil
	}
	d.text = text
	if disk != d.base {
		d.conflict = true
		return nil
	}
	if strings.Contains(d.base, "\r\n") {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	if disk != text {
		tmp := filepath.Join(filepath.Dir(path), ".versta-"+host.NewID())
		out, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return err
		}
		defer root.Remove(tmp)
		_, err = out.WriteString(text)
		if e := out.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
		if err = root.Rename(tmp, path); err != nil {
			return err
		}
	}
	delete(s.drafts, key)
	return nil
}
