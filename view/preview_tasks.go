package view

import (
	"context"
	"maps"
	"reflect"
	"time"
)

// highlightGrace is how long a file waits for its colors. Most take less,
// and go to the page once instead of as text and again in color.
const highlightGrace = 50 * time.Millisecond

// Only the loop may replace a published snapshot. A canceled context is
// also the generation token for two successive opens of the same path.
type previewTasks struct {
	rows   []FileRow
	more   bool
	ctx    context.Context
	cancel context.CancelFunc
	slots  chan struct{}
	grace  time.Duration
}

func (p *previewTasks) stop() {
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

func (s *Store) requestFiles(root string) {
	p, i := &s.preview, &s.insp
	p.stop()
	i.filesDirty = false
	session := s.currentID()
	sameProject := i.filesFor == root && i.filesSession == session
	if !sameProject {
		p.rows = nil
		p.more = false
	}
	old := i.files
	i.filesFor, i.filesSession = root, session
	// Standalone projections (without a running store) have no job consumer.
	if p.ctx == nil {
		i.files = s.filesPane(root)
		return
	}
	ctx, cancel := context.WithCancel(p.ctx)
	p.cancel = cancel
	header := s.fileHeader(root)
	path, source, opened := i.picked, i.sourceFiles[i.picked], maps.Clone(i.opened)
	if path != "" {
		header.File = &FilePreview{Path: path, Lines: []string{}, Loading: true}
	}
	if sameProject && p.rows != nil {
		header.Rows = append(header.Rows, p.rows...)
		for n := range header.Rows {
			header.Rows[n].Picked = header.Rows[n].Path == path
		}
		header.More = p.more
	}
	var shown *FilePreview
	if sameProject && old != nil && old.File != nil && old.File.Path == path && !old.File.Loading && !old.File.Failed {
		// Same-file refresh keeps the readable version in place.
		shown = old.File
		header.File = shown
	}
	replace := func(next *FilesPane) {
		// An equal snapshot keeps its identity: differ sends nothing for it.
		if !reflect.DeepEqual(i.files, next) {
			i.files = next
		}
	}
	replace(header)
	valid := func() bool {
		return ctx.Err() == nil && !i.filesDirty && i.open && i.tab == TabFiles && i.files != nil && i.picked == path &&
			i.sourceFiles[path] == source && s.currentID() == session && s.c.Current != nil && s.c.Current.Cwd == root
	}
	post := func(update func(*FilesPane)) {
		s.post(ctx, func() {
			if !valid() {
				return
			}
			next := *i.files
			update(&next)
			replace(&next)
		})
	}
	run := func(work func()) {
		go func() {
			select {
			case <-ctx.Done():
				return
			case p.slots <- struct{}{}:
			}
			defer func() { <-p.slots }()
			if ctx.Err() == nil {
				work()
			}
		}()
	}
	if path != "" {
		run(func() {
			done := false // on the loop: a late plain text never replaces the colors
			var late *time.Timer
			file := loadPreview(root, path, source, func(text *FilePreview) bool {
				if shown != nil && shown.Source == source {
					return ctx.Err() == nil // text without its colors would only flash
				}
				show := func() {
					post(func(next *FilesPane) {
						if !done {
							next.File = text
						}
					})
				}
				if p.grace > 0 {
					late = time.AfterFunc(p.grace, show)
				} else {
					show() // no wait: always ahead of the colors
				}
				return ctx.Err() == nil
			})
			if late != nil {
				late.Stop()
			}
			if shown != nil && reflect.DeepEqual(shown, file) {
				file = shown
			}
			post(func(next *FilesPane) { done, next.File = true, file })
		})
	}
	run(func() {
		tree := &FilesPane{Rows: []FileRow{}}
		scanTree(ctx, root, opened, path, tree)
		post(func(next *FilesPane) {
			p.rows, p.more = tree.Rows, tree.More
			next.Rows, next.More = tree.Rows, tree.More
		})
	})
}
