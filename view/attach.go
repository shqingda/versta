package view

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// maxAttached bounds the attachments of one prompt: they cross to the kernel in
// one line, in base64 (proto.MaxLine).
const maxAttached = 10 << 20

func (s *Store) currentID() string {
	if s.c.Current == nil {
		return ""
	}
	return s.c.Current.ID
}

func detectMediaType(name string, data []byte) string {
	kind := http.DetectContentType(data)
	if i := strings.IndexByte(kind, ';'); i >= 0 {
		kind = strings.TrimSpace(kind[:i])
	}
	if kind == "application/octet-stream" || kind == "text/plain" {
		if ext := mime.TypeByExtension(filepath.Ext(name)); ext != "" {
			if i := strings.IndexByte(ext, ';'); i >= 0 {
				ext = strings.TrimSpace(ext[:i])
			}
			if ext != "" && !strings.HasPrefix(ext, "image/") {
				kind = ext
			}
		}
	}
	return kind
}

func addAttachment(attachments []proto.Image, name string, data []byte) ([]proto.Image, error) {
	kind := detectMediaType(name, data)
	total := len(data)
	for _, a := range attachments {
		total += len(a.Data)
	}
	if total > maxAttached {
		return nil, errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
	}
	return append(attachments, proto.Image{ID: rand.Text(), Name: name, MediaType: kind, Data: data}), nil
}

// Capture the binding, not just its ID: switching away and back invalidates a picker.
func (v *Versta) attachmentTarget(id string) (*proto.Session, string) {
	var target *proto.Session
	var cwd string
	v.s.call(func() {
		if v.s.isCurrent(id) == nil {
			target = v.s.c.Current
			cwd = target.Cwd
		}
	})
	return target, cwd
}

func (v *Versta) commitAttachments(target *proto.Session, batch []proto.Image) error {
	if target == nil {
		return errNoSession
	}
	return v.s.composerAction(target.ID, func() ([]proto.Command, error) {
		if v.s.c.Current != target {
			return nil, errNoSession
		}
		if len(batch) == 0 {
			return nil, nil
		}
		all := append(slices.Clone(v.s.c.DraftImages), batch...)
		total := 0
		for _, image := range all {
			total += len(image.Data)
		}
		if total > maxAttached {
			return nil, errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
		}
		return v.s.c.SetDraftImages(all)
	})
}

// Read a bounded batch outside the serial view loop. Only commit complete batches.
func (v *Versta) attachPaths(target *proto.Session, cwd string, paths []string) ([]string, error) {
	mention := []string{}
	var batch []proto.Image
	left := maxAttached
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, errorString(locales.AttachmentMissing())
			}
			return nil, err
		}
		if st.Mode().IsRegular() {
			kind := or(mime.TypeByExtension(filepath.Ext(p)), "application/octet-stream")
			if strings.HasPrefix(kind, "video/") || st.Size() > int64(left) && !strings.HasPrefix(kind, "image/") {
				// The agent reads it from where it is.
				batch = append(batch, proto.Image{ID: rand.Text(), Name: filepath.Base(p), MediaType: kind, Path: p})
				continue
			}
			if st.Size() > int64(left) {
				return nil, errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
			}
			f, err := os.Open(p)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return nil, errorString(locales.AttachmentMissing())
				}
				return nil, err
			}
			data, err := io.ReadAll(io.LimitReader(f, int64(left)+1))
			f.Close()
			if err != nil {
				return nil, err
			}
			batch, err = addAttachment(batch, filepath.Base(p), data)
			if err != nil {
				return nil, err
			}
			left -= len(data)
			continue
		}
		if !st.IsDir() {
			return nil, errorString(locales.AttachmentUnsupported())
		}
		if rel, err := filepath.Rel(cwd, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			p = rel
		}
		mention = append(mention, p)
	}
	return mention, v.commitAttachments(target, batch)
}

func attachmentKind(a proto.Image) string {
	if strings.HasPrefix(a.MediaType, "video/") {
		return "video"
	}
	return "file"
}

func attachmentKey(session string, entry, index int, a proto.Image) string {
	if len(a.Data) == 0 && a.Path == "" || session == "" {
		return ""
	}
	if a.ID != "" {
		return session + ":" + a.ID
	}
	return session + ":" + strconv.Itoa(entry) + ":" + strconv.Itoa(index)
}

// DownloadAttachment saves an available original from the current session.
func (v *Versta) DownloadAttachment(key string) (string, error) {
	var file proto.Image
	v.s.call(func() {
		id := v.s.currentID()
		find := func(entry int, files []proto.Image) bool {
			for i, a := range files {
				if key != "" && key == attachmentKey(id, entry, i, a) {
					file = a
					return true
				}
			}
			return false
		}
		if find(-1, v.s.c.DraftImages) {
			return
		}
		for _, e := range v.s.c.Entries {
			if e.Role == client.User && find(e.Key, e.Images) {
				return
			}
		}
	})
	var in io.Reader = bytes.NewReader(file.Data)
	if len(file.Data) == 0 {
		if file.Path == "" {
			return "", nil
		}
		f, err := os.Open(file.Path)
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		defer f.Close()
		in = f
	}
	name := filepath.Base(file.Name)
	if name == "" || name == "." || name == "/" || name == ".." {
		name = "attachment"
		if exts, _ := mime.ExtensionsByType(file.MediaType); len(exts) > 0 {
			name += exts[0]
		}
	}
	path := v.DownloadPath(name)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return "", err
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
