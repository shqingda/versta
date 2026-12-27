package host

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInstructionFiles(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	ogma := filepath.Join(home, "ogma")
	cwd := filepath.Join(repo, "web")
	for _, name := range []string{
		filepath.Join(ogma, "AGENTS.md"), filepath.Join(home, ".claude", "CLAUDE.md"),
		filepath.Join(repo, ".git", "HEAD"), filepath.Join(repo, "AGENTS.md"), filepath.Join(repo, "CLAUDE.md"),
		filepath.Join(cwd, "CLAUDE.md"), filepath.Join(cwd, ".ogma", "AGENTS.md"),
	} {
		if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for engine, want := range map[string][]string{
		"":       {filepath.Join(ogma, "AGENTS.md"), filepath.Join(repo, "AGENTS.md"), filepath.Join(cwd, "CLAUDE.md"), filepath.Join(cwd, ".ogma", "AGENTS.md")},
		"claude": {filepath.Join(home, ".claude", "CLAUDE.md"), filepath.Join(repo, "CLAUDE.md"), filepath.Join(cwd, "CLAUDE.md")},
		"codex":  {filepath.Join(repo, "AGENTS.md")},
	} {
		if got := InstructionFiles(engine, cwd, ogma); !slices.Equal(got, want) {
			t.Errorf("%q reads %v, want %v", engine, got, want)
		}
	}
}
