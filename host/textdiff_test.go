package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestTextDiffLeavesOutWhatIsNotText(t *testing.T) {
	text, binary, large, latin := "a\n", "a\x00b", strings.Repeat("x", maxDiffBytes+1), "caf\xe9"
	if d := TextDiff("f", nil, &text); d.Binary || d.Large || d.Before != nil || *d.After != text {
		t.Error(d)
	}
	for _, s := range []*string{&binary, &latin} {
		if d := TextDiff("f", s, &text); !d.Binary || *d.Before != "" || *d.After != "" {
			t.Error(d)
		}
	}
	if d := TextDiff("f", &large, nil); !d.Large || d.Binary || *d.Before != "" || d.After != nil {
		t.Error(d.Large, d.Binary)
	}
}

func TestCountLines(t *testing.T) {
	var counter lineCounter
	for text, want := range map[string]lines{"": {}, "a": {added: 1}, "a\nb\n": {added: 2}, "a\x00\n": {binary: true}, strings.Repeat("ab\n", 30000) + "c": {added: 30001}} {
		p := filepath.Join(t.TempDir(), "f")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := counter.countLines(p); got != want {
			t.Errorf("%.8q: %+v, want %+v", text, got, want)
		}
	}
}

func TestImageSnapshots(t *testing.T) {
	old := "\x89PNG\r\n\x1a\n\x00a"
	next := old + "b"
	for _, pair := range [][2]*string{{&old, &next}, {nil, &next}, {&old, nil}} {
		d := TextDiff("a.png", pair[0], pair[1])
		if !d.Binary || (d.OldImage != "") != (pair[0] != nil) || (d.NewImage != "") != (pair[1] != nil) || d.OldImage == d.NewImage {
			t.Fatal(d)
		}
	}
	huge := old + strings.Repeat("z", maxDiffBytes)
	if d := TextDiff("a.png", &huge, &next); d.OldImage != "" || !strings.HasPrefix(d.NewImage, "data:image/png;base64,") {
		t.Fatal(d)
	}
}

func TestWorkspaceImageHistory(t *testing.T) {
	dir, git, write := integrityRepo(t)
	name := "demo.png"
	path := filepath.Join(dir, name)
	read := func() proto.ChangeDiff {
		t.Helper()
		d, err := workspaceDiff(t.Context(), proto.WorkspaceQuery{Cwd: dir, Path: path})
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	png := "\x89PNG\r\n\x1a\n\x00"
	write(name, png+"old")
	added := read()
	if added.Before != nil || added.NewImage == "" {
		t.Fatal(added)
	}
	git("add", name)
	git("-c", "user.name=fixture", "-c", "user.email=test@example.invalid", "commit", "-qm", "image")
	write(name, png+"new")
	changed := read()
	if changed.OldImage != added.NewImage || changed.NewImage == "" || changed.NewImage == changed.OldImage {
		t.Fatal(changed)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	deleted := read()
	if deleted.After != nil || deleted.NewImage != "" || deleted.OldImage != added.NewImage {
		t.Fatal(deleted)
	}
}
