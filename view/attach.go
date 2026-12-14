package view

import (
	"crypto/rand"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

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
func (v *Versta) attachPaths(paths []string) ([]string, error) {
	mention := []string{}
	return mention, v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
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
