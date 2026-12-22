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

func TestHTMLVersions(t *testing.T) {
	dir := t.TempDir()
	name := "index.HTM"
	text := "<h1>Hello</h1>"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []bool{true, false} {
		f := readPreview(dir, name, source)
		if !f.HTML || f.Source != source || f.Lines[0] != text {
			t.Fatal(f)
		}
	}
	empty := ""
	for op, pair := range map[string][2]*string{"add": {nil, &empty}, "delete": {&text, nil}, "modify": {&text, &empty}} {
		d := changeDiff(proto.ChangeDiff{Path: name, Before: pair[0], After: pair[1]})
		if d.Operation != op || d.OldHTML != pair[0] || d.NewHTML != pair[1] {
			t.Fatal(d)
		}
	}
	if d := changeDiff(proto.ChangeDiff{Path: name, After: &empty, Large: true}); d.NewHTML != nil {
		t.Fatal(d)
	}
}

// A link of a reply shows the file it names, at its line.
func TestOpenFileLink(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir, nil, nil)
	s.c.Current = &proto.Session{ID: "session", Cwd: dir}
	s.insp.open = true
	for i, path := range []string{"src/main.go", filepath.Join(dir, "src/main.go")} {
		if _, err := s.openFileLink(path, 12); err != nil {
			t.Fatal(err)
		}
		if tree := s.filesPane(dir); s.insp.tab != TabFiles || tree.File == nil || tree.File.Path != "src/main.go" || tree.Jump == nil || *tree.Jump != (FileJump{"src/main.go", 12, i + 1}) {
			t.Fatalf("%q: %+v", path, tree)
		}
	}
	if _, err := s.openFileLink("src/gone.go", 0); err == nil {
		t.Error("a missing file opened")
	}
}

func TestHighlightCode(t *testing.T) {
	v := &Versta{}
	lines := v.HighlightCode("go", "package main\n\nvar a = 1\n")
	if len(lines) != 3 || len(lines[0]) == 0 || lines[0][0] != (Tok{"k", "package"}) {
		t.Errorf("%+v", lines)
	}
	if got := v.HighlightCode("no-such", "a"); got != nil {
		t.Errorf("%+v", got)
	}
}
