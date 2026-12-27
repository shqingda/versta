package host

import (
	"os"
	"path/filepath"

	"github.com/shqingda/versta/host/skills"
)

// InstructionFiles are the instruction files the agent engine ("" is Ogma)
// reads in cwd, from general to specific. ogmaHome is where Ogma keeps its
// data; the lookup follows each agent's own.
func InstructionFiles(engine, cwd, ogmaHome string) []string {
	home, _ := os.UserHomeDir()
	var out []string
	add := func(path string) bool {
		if !filepath.IsAbs(path) || !regularFileExists(path) {
			return false
		}
		out = append(out, path)
		return true
	}
	dirs := skills.ProjectDirs(cwd)
	switch engine {
	case "claude":
		add(filepath.Join(home, ".claude", "CLAUDE.md"))
		for _, dir := range dirs {
			add(filepath.Join(dir, "CLAUDE.md"))
			add(filepath.Join(dir, ".claude", "CLAUDE.md"))
			add(filepath.Join(dir, "CLAUDE.local.md"))
		}
		return out
	case "codex":
		add(filepath.Join(home, ".codex", "AGENTS.md"))
	case "":
		add(filepath.Join(ogmaHome, "AGENTS.md"))
	}
	for _, dir := range dirs {
		if !add(filepath.Join(dir, "AGENTS.md")) && engine != "codex" {
			add(filepath.Join(dir, "CLAUDE.md"))
		}
	}
	if engine == "" {
		add(filepath.Join(cwd, ".ogma", "AGENTS.md"))
	}
	return out
}
