package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/client"
	"github.com/shqingda/stratum/llm"
	"github.com/shqingda/stratum/locales"
)

// maxImage is the largest picture sent inline; a larger one goes as a
// path the model opens itself.
const maxImage = 3_500_000

var imageTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}

// attachment is a picture sent with the prompt, or a file it names.
type attachment struct {
	name  string
	path  string
	img   *llm.Image
	thumb ui.ImageSource
}

// attachPaths adds files: pictures inline, the rest by path.
func (a *App) attachPaths(paths []string) {
	for _, path := range paths {
		if slicesHas(a.attached, path) {
			continue
		}
		at := attachment{name: filepath.Base(path), path: path}
		if mt, ok := imageTypes[strings.ToLower(filepath.Ext(path))]; ok {
			if b, err := os.ReadFile(path); err == nil && len(b) <= maxImage {
				at.img = &llm.Image{MediaType: mt, Data: b}
				at.thumb, _ = ui.DecodeImage(b)
			}
		}
		a.attached = append(a.attached, at)
	}
}

func slicesHas(list []attachment, path string) bool {
	for _, at := range list {
		if at.path == path {
			return true
		}
	}
	return false
}

// attachPNG adds a pasted picture.
func (a *App) attachPNG(b []byte) {
	if len(b) > maxImage {
		a.err = locales.ImageTooLarge()
		return
	}
	thumb, _ := ui.DecodeImage(b)
	a.attached = append(a.attached, attachment{name: locales.PastedImage(), img: &llm.Image{MediaType: "image/png", Data: b}, thumb: thumb})
}

// TODO(mygo 1.0): ui.Services is gone: take c := ui.Current() before a goroutine starts and change signals in c.Post
// paste takes files or a picture on the clipboard as attachments; text
// pastes as usual.
func (a *App) paste() bool {
	data := ui.Current().Clipboard().Data(transfer.FileList, transfer.PNG)
	if b, err := data.Read(transfer.FileList); err == nil {
		var paths []string
		for _, line := range strings.Split(string(b), "\n") {
			if u, err := url.Parse(strings.TrimSpace(line)); err == nil && u.Scheme == "file" {
				paths = append(paths, u.Path)
			}
		}
		if len(paths) > 0 {
			a.attachPaths(paths)
			return true
		}
	}
	if b, err := data.Read(transfer.PNG); err == nil {
		a.attachPNG(b)
		return true
	}
	return false
}

// pickFiles is the system's open panel, for any number of files.
func pickFiles() []string {
	paths, _ := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: locales.AttachAdd(), Multiple: true})
	return paths
}

// choose asks for files with the system's open panel.
func (a *App) choose() {
	if a.pick == nil || a.update == nil {
		return
	}
	go func() {
		if paths := a.pick(); len(paths) > 0 {
			a.post(func() { a.attachPaths(paths) })
		}
	}()
}

// prompt is the draft with the files it names, and the pictures it sends.
func (a *App) prompt() (string, []llm.Image) {
	text := a.expandCommand(strings.TrimSpace(a.draft))
	if len(a.mentionSessions) > 0 {
		refs := make([]string, len(a.mentionSessions))
		for i, id := range a.mentionSessions {
			refs[i] = "@session:" + id
		}
		prefix := strings.Join(refs, " ")
		if text != "" {
			text = prefix + " " + text
		} else {
			text = prefix
		}
	}
	var files []string
	var images []llm.Image
	for _, at := range a.attached {
		if at.img != nil {
			images = append(images, *at.img)
		} else {
			files = append(files, at.path)
		}
	}
	if len(files) > 0 {
		if text != "" {
			text += "\n\n"
		}
		text += locales.AttachmentsHeader() + "\n" + strings.Join(files, "\n")
	}
	return text, images
}

// attachmentTokens are the files attached, as grey tokens of the attached
// row, a picture's own small image in place of the symbol.
func (a *App) attachmentTokens() {
	for i, at := range a.attached {
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
		if a.clicked(a.token(fmt.Sprint("unattach:", i), "file", at.thumb, at.name)) {
			a.attached = append(a.attached[:i:i], a.attached[i+1:]...)
			return
		}
	}
}

// noImages says the session's model may not see pictures it is sent.
func (a *App) noImages() bool {
	cur := a.C.Current
	if cur == nil {
		return false
	}
	has := false
	for _, at := range a.attached {
		has = has || at.img != nil
	}
	for _, m := range a.C.Models {
		if m.ID == cur.Model {
			return has && !m.Images
		}
	}
	return false
}

// sentImages are the pictures of a user message, small.
func (a *App) sentImages(e *client.Entry) {
	if a.thumbs == nil {
		a.thumbs = newLRU[string, ui.ImageSource](64)
	}
	ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for i := range e.Images {
			key := fmt.Sprint(e.Key, ":", i)
			src, ok := a.thumbs.Get(key)
			if !ok {
				src, _ = ui.DecodeImage(e.Images[i].Data)
				a.thumbs.Put(key, src)
			}
			if src == nil {
				continue
			}
			w, h := ui.ImageSize(src)
			if h > 0 {
				w = min(w*120/h, 240)
			}
			// TODO(mygo 1.0): .Size(w) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Image(func() ui.ImageSource { return src }).Fit(ui.Cover).Key(i).Style(s.Width(w), s.Height(120), s.Radius(12))
		}
	})
}
