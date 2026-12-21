package view

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func previewStore(t *testing.T) (*Store, string) {
	t.Helper()
	dir := t.TempDir()
	s := NewStore(dir, nil, nil)
	s.c.Current = &proto.Session{ID: "s", Cwd: dir}
	s.insp.open, s.insp.tab = true, TabFiles
	s.preview.ctx = t.Context()
	s.preview.slots = make(chan struct{}, 2)
	t.Cleanup(s.preview.stop)
	return s, dir
}

func drainUntil(t *testing.T, s *Store, done func() bool) {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for !done() {
		select {
		case job := <-s.jobs:
			job()
		case <-timer.C:
			t.Fatal("preview did not converge")
		}
	}
}

func TestPreviewLatestAndImmutable(t *testing.T) {
	s, dir := previewStore(t)
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	pick := func(path string) {
		if err := s.pickFile(path); err != nil {
			t.Fatal(err)
		}
		s.requestFiles(dir)
	}
	write("package old")
	pick("a.go")
	// Wait for stale work to queue up without publishing it.
	deadline := time.Now().Add(4 * time.Second)
	for len(s.jobs) < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(s.jobs) < 3 {
		t.Fatal("expected tree, text and highlighted file")
	}
	// Invalidation and the next projection are separate loop turns.
	// Even a result for the same path must not populate the old snapshot.
	s.insp.filesDirty = true
	before := s.insp.files
	for len(s.jobs) > 0 {
		(<-s.jobs)()
	}
	if s.insp.files != before {
		t.Fatal("stale result published between invalidation and refresh")
	}
	pick("missing")
	write("package fresh")
	pick("a.go")
	loading := s.insp.files
	if !loading.File.Loading || len(loading.File.Lines) != 0 {
		t.Fatal("old text exposed")
	}
	var plain *FilePreview
	drainUntil(t, s, func() bool {
		p := s.insp.files.File
		if p.Loading {
			return false
		}
		if p.Failed || len(p.Lines) != 1 || p.Lines[0] != "package fresh" {
			t.Fatalf("stale preview: %#v", p)
		}
		if p.Toks == nil {
			plain = p
		}
		return len(p.Toks) > 0 && len(s.insp.files.Rows) > 0
	})
	if !loading.File.Loading || plain == nil || plain.Toks != nil {
		t.Fatal("published snapshots mutated")
	}
	pick("gone")
	drainUntil(t, s, func() bool { return s.insp.files.File.Failed })
	s.insp.open = false
	s.inspectorView()
	if s.preview.cancel != nil || s.insp.files != nil {
		t.Fatal("closed pane still active")
	}
}

// A file whose colors are quick goes to the page once, and reading it
// again unchanged sends nothing at all.
func TestPreviewSendsOnce(t *testing.T) {
	s, dir := previewStore(t)
	s.preview.grace = time.Hour
	path := filepath.Join(dir, "a.go")
	if err := os.WriteFile(path, []byte("package one"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.pickFile("a.go"); err != nil {
		t.Fatal(err)
	}
	s.requestFiles(dir)
	drainUntil(t, s, func() bool {
		p := s.insp.files.File
		if !p.Loading && p.Toks == nil {
			t.Fatal("sent without its colors")
		}
		return !p.Loading && len(s.insp.files.Rows) > 0
	})
	refresh := func() {
		t.Helper()
		s.requestFiles(dir)
		for range 2 { // the file and the tree
			select {
			case job := <-s.jobs:
				job()
			case <-time.After(5 * time.Second):
				t.Fatal("refresh did not finish")
			}
		}
	}
	shown := s.insp.files
	refresh()
	if s.insp.files != shown {
		t.Fatal("unchanged files sent again")
	}
	if err := os.WriteFile(path, []byte("package two"), 0600); err != nil {
		t.Fatal(err)
	}
	refresh()
	if f := s.insp.files.File; f.Lines[0] != "package two" || f.Toks == nil {
		t.Fatalf("change not shown in color: %#v", f)
	}
}

func TestPreviewBlockedWorkerDoesNotBlockLoop(t *testing.T) {
	s, dir := previewStore(t)
	s.preview.slots <- struct{}{}
	s.preview.slots <- struct{}{}
	if err := s.pickFile("a"); err != nil {
		t.Fatal(err)
	}
	s.requestFiles(dir)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	s.post(ctx, func() { s.insp.open = false; s.inspectorView() })
	drainUntil(t, s, func() bool { return !s.insp.open })
	<-s.preview.slots
	<-s.preview.slots
	if s.insp.files != nil {
		t.Fatal("late result after cancellation")
	}
}

func TestInspectorSnapshotComparison(t *testing.T) {
	d := newDiffer()
	p := &InspectorView{Tree: &FilesPane{File: &FilePreview{Path: "a"}}}
	changed := func(want bool) {
		t.Helper()
		if (len(d.single(nil, CollInspector, p)) > 0) != want {
			t.Fatal("wrong change detection")
		}
	}
	changed(true)
	changed(false)
	p.Maximized = true
	changed(true)
	p.Tree = &FilesPane{File: &FilePreview{Path: "b"}}
	changed(true)
	changed(false)
	p = nil
	changed(true)
	changed(false)
}

func TestPreviewPublicationCost(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), []byte("package main\n"+strings.Repeat("// sample comment\n", 1000)), 0600); err != nil {
		t.Fatal(err)
	}
	var plain *FilePreview
	colored := loadPreview(dir, "sample.go", false, func(file *FilePreview) bool {
		plain = file
		return true
	})
	if plain == nil || len(colored.Toks) == 0 {
		t.Fatal("missing progressive preview")
	}
	d := newDiffer()
	size := func(file *FilePreview) int {
		ops := d.single(nil, CollInspector, &InspectorView{Tree: &FilesPane{File: file}})
		data, err := json.Marshal(ops)
		if err != nil {
			t.Fatal(err)
		}
		return len(data)
	}
	first, second := size(plain), size(colored)
	t.Logf("inspector operation bytes: plain %d, highlighted %d, combined %d", first, second, first+second)
}

func BenchmarkUnchangedPreview(b *testing.B) {
	for _, n := range []int{0, 4 << 20} {
		label := "empty"
		if n > 0 {
			label = "image"
		}
		b.Run(label, func(b *testing.B) {
			d := newDiffer()
			p := &InspectorView{Tree: &FilesPane{File: &FilePreview{Path: "image.png", ImageData: strings.Repeat("a", n)}}}
			d.single(nil, CollInspector, p)
			b.ReportAllocs()
			for b.Loop() {
				if len(d.single(nil, CollInspector, p)) != 0 {
					b.Fatal("resent preview")
				}
			}
		})
	}
}

func TestPreviewRefreshAndProjectChange(t *testing.T) {
	s, one := previewStore(t)
	two := t.TempDir()
	for dir, body := range map[string]string{one: "first", two: "second"} {
		if err := os.WriteFile(filepath.Join(dir, "same.txt"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	open := func(dir string) {
		s.c.Current = &proto.Session{ID: dir, Cwd: dir}
		if err := s.pickFile("same.txt"); err != nil {
			t.Fatal(err)
		}
		s.requestFiles(dir)
	}
	open(one)
	drainUntil(t, s, func() bool { return !s.insp.files.File.Loading })
	old := s.insp.files.File
	open(one)
	if s.insp.files.File != old {
		t.Fatal("same file was blanked on refresh")
	}
	open(two)
	if !s.insp.files.File.Loading {
		t.Fatal("previous project visible while loading")
	}
	drainUntil(t, s, func() bool { return !s.insp.files.File.Loading })
	if s.insp.files.File.Lines[0] != "second" || old.Lines[0] != "first" {
		t.Fatal("wrong project")
	}
}
