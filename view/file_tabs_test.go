package view

import (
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
