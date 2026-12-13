package view

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestFileTabs(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, nil, nil)
	s.c.Current = &proto.Session{ID: "session", Cwd: dir}
	for _, path := range []string{"src/main.go", "README.md", "src/main.go"} {
		if err := s.pickFile(path); err != nil {
			t.Fatal(err)
		}
	}
	tree := s.filesPane(dir)
	if len(tree.Tabs) != 2 || tree.File.Path != "src/main.go" || !s.insp.opened["src"] {
		t.Fatal(tree)
	}
	s.insp.treeHidden = true
	s.insp.tab, s.insp.open = TabFiles, true
	if _, err := s.shortcut("close"); err != nil || s.insp.picked != "README.md" || !s.insp.open {
		t.Fatal("close should select the adjacent file")
	}
	s.closeFile("README.md")
	if s.insp.treeHidden || s.insp.picked != "" {
		t.Fatal("closing last file should reveal tree")
	}
	if err := s.pickFile("main.go"); err != nil {
		t.Fatal(err)
	}
	if tree := s.filesPane(t.TempDir()); len(tree.Tabs) > 0 || tree.File != nil {
		t.Fatal("file selection leaked between projects")
	}
}

func TestFileTabsOfOneName(t *testing.T) {
	dir := t.TempDir()
	s := NewStore(dir, nil, nil)
	s.c.Current = &proto.Session{ID: "session", Cwd: dir}
	for _, path := range []string{"main.go", "cmd/app/main.go", "cmd/app/run.go"} {
		if err := s.pickFile(path); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []string{"main.go", "app/main.go", "run.go"} {
		if got := s.filesPane(dir).Tabs[i].Name; got != want {
			t.Errorf("tab %d is %q, want %q", i, got, want)
		}
	}
}

func TestFileIcons(t *testing.T) {
	for name, want := range map[string]string{"add.go": "code", "add_test.go": "test", "go.mod": "config", "README.md": "doc", "foo.spec.ts": "test", "file": ""} {
		if got := fileIcon(name); got != want {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestMarkdownPreview(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root, nil, nil)
	s.c.Current = &proto.Session{ID: "s", Cwd: root}
	path := "README.MD"
	if err := os.WriteFile(filepath.Join(root, path), []byte("# Title\n\nhello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.pickFile(path); err != nil {
		t.Fatal(err)
	}
	if f := s.filesPane(root).File; !f.Markdown || f.Source || len(f.Lines) != 3 {
		t.Fatal(f)
	}
	s.insp.sourceFiles = map[string]bool{path: true}
	if f := s.filesPane(root).File; !f.Source || f.Lines[0] != "# Title" {
		t.Fatal(f)
	}
	s.closeFile(path)
	if s.insp.sourceFiles[path] {
		t.Fatal("source override survived closing file")
	}
}

func TestEditorKeepsConflict(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "code")
	s := NewStore(dir, nil, nil)
	s.fileRoot(dir)
	s.insp.picked = "code"
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write("one\r\n")
	if err := s.editDocument("code", "", "begin", ""); err != nil {
		t.Fatal(err)
	}
	id := s.filesPane(dir).File.EditID
	write("other")
	if err := s.editDocument("code", id, "save", "two\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "other" || !s.filesPane(dir).File.Conflict || s.filesPane(dir).File.Draft != "two\n" {
		t.Fatal("lost changes")
	}
	write("one\r\n")
	if err := s.editDocument("code", id, "save", "two\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != "two\r\n" {
		t.Fatal(string(b))
	}
}
