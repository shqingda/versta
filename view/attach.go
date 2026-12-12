package view

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// attachment is an image that goes with the next prompt.
type attachment struct {
	id, name string
	image    proto.Image
}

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

// attach has the image data go with the open session's next prompt.
func (s *Store) attach(name string, data []byte) error {
	id := s.currentID()
	if id == "" {
		return errNoSession
	}
	kind := http.DetectContentType(data)
	if !imageTypes[kind] {
		return errorString(locales.NotAnImage(name))
	}
	total := len(data)
	for _, a := range s.attached[id] {
		total += len(a.image.Data)
	}
	if total > maxAttached {
		return errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
	}
	if s.attached == nil {
		s.attached = map[string][]attachment{}
	}
	s.attachments++
	s.attached[id] = append(s.attached[id], attachment{strconv.Itoa(s.attachments), name, proto.Image{MediaType: kind, Data: data}})
	return nil
}

// attachPaths attaches the images among paths and returns the others, those
// in the session's folder relative to it.
func (v *Versta) attachPaths(paths []string) ([]string, error) {
	mention := []string{}
	return mention, v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		for _, p := range paths {
			if imageFile(p) {
				if st, err := os.Stat(p); err == nil && st.Size() > maxAttached {
					return nil, errorString(locales.AttachedTooMuch(strconv.Itoa(maxAttached >> 20)))
				}
				data, err := os.ReadFile(p)
				if err != nil {
					return nil, err
				}
				if err := v.s.attach(filepath.Base(p), data); err != nil {
					return nil, err
				}
				continue
			}
			if rel, err := filepath.Rel(v.s.c.Current.Cwd, p); err == nil && !strings.HasPrefix(rel, "..") {
				p = rel
			}
			mention = append(mention, p)
		}
		return nil, nil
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
