package view

import (
	"crypto/rand"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// maxAttached bounds the images of one prompt: they cross to the kernel in
// one line, in base64 (proto.MaxLine).
const maxAttached = 10 << 20

// imageTypes are what models take.
var imageTypes = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func (s *Store) currentID() string {
	if s.c.Current == nil {
		return ""
	}
	return s.c.Current.ID
}

func addImage(images []proto.Image, name string, data []byte) ([]proto.Image, error) {
	kind := http.DetectContentType(data)
	if !imageTypes[kind] {
		return nil, errorString(locales.NotAnImage(name))
	}
	total := len(data)
	for _, a := range images {
		total += len(a.Data)
	}
	if total > maxAttached {
		return nil, errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
	}
	return append(images, proto.Image{ID: rand.Text(), Name: name, MediaType: kind, Data: data}), nil
}

// attachPaths attaches the images among paths and returns the others, those
// in the session's folder relative to it.
func (v *Versta) attachPaths(paths []string) ([]string, error) {
	mention := []string{}
	return mention, v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		images := v.s.c.DraftImages
		for _, p := range paths {
			if imageFile(p) {
				if st, err := os.Stat(p); err == nil && st.Size() > maxAttached {
					return nil, errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return nil, err
				}
				images, err = addImage(images, filepath.Base(p), data)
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
		if len(images) == len(v.s.c.DraftImages) {
			return nil, nil
		}
		return v.s.c.SetDraftImages(images)
	})
}

// imageFile tells an image by how it begins.
func imageFile(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := f.Read(head)
	return imageTypes[http.DetectContentType(head[:n])]
}
