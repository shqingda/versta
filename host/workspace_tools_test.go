package host

import (
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestProjectMemoryAndFormatters(t *testing.T) {
	repo := t.TempDir()
	if err := WriteMemory("project", repo, "# Project Rules\n- Keep it clean\n"); err != nil {
		t.Fatal(err)
	}
	mem, err := ReadMemory("project", repo)
	if err != nil || mem != "# Project Rules\n- Keep it clean\n" {
		t.Fatalf("ReadMemory: %q err=%v", mem, err)
	}
	if err := SaveProjectFormatters(repo, []proto.FormatterInfo{{Command: []string{"gofmt", "-w"}, Extensions: []string{".go"}}}); err != nil {
		t.Fatal(err)
	}
}
