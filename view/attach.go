package view

import (
	"crypto/rand"
	"mime"
	"net/http"
	"os"
	"path/filepath"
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

// attachPaths persists regular files among paths as attachments and returns
// directories or non-existent paths as mentions (relative to cwd when inside it).
func (v *Versta) attachPaths(sessionID string, paths []string) ([]string, error) {
	mention := []string{}
	return mention, v.s.act(func() ([]proto.Command, error) {
		if v.s.isCurrent(sessionID) != nil {
			return nil, errNoSession
		}
		attachments := v.s.c.DraftImages
		for _, p := range paths {
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				if st.Size() > maxAttached {
					return nil, errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return nil, err
				}
				attachments, err = addAttachment(attachments, filepath.Base(p), data)
				if err != nil {
					return nil, err
				}
				continue
			}
			if rel, err := filepath.Rel(v.s.c.Current.Cwd, p); err == nil && !strings.HasPrefix(rel, "..") {
				p = rel
			}
			mention = append(mention, p)
		}
		if len(attachments) == len(v.s.c.DraftImages) {
			return nil, nil
		}
		return v.s.c.SetDraftImages(attachments)
	})
}

func attachmentKind(a proto.Image) string {
	if strings.HasPrefix(a.MediaType, "video/") {
		return "video"
	}
	return "file"
}

func attachmentKey(session string, entry, index int, a proto.Image) string {
	if len(a.Data) == 0 || session == "" {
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
	if len(file.Data) == 0 {
		return "", nil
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
	_, err = out.Write(file.Data)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}
