package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// setPath gives this process, and so Ogma and the commands it runs, the
// PATH of the user's terminal. An app opened from the Dock or Finder gets
// only the system's folders, without go, node or what Homebrew installed.
// Agents installed where the user's shell does not look are found too.
// extra, the folder of the tools that come with the app, goes last.
func setPath(extra string, allowLoginShell bool) {
	path := os.Getenv("PATH")
	if allowLoginShell && os.Getenv("TERM") == "" { // not started from a terminal
		path = joinPath(shellPath(os.Getenv("SHELL")), path)
	}
	var agents string
	if home, err := os.UserHomeDir(); err == nil {
		agents = strings.Join([]string{home + "/.opencode/bin", home + "/Library/pnpm/bin", home + "/.local/bin"}, string(os.PathListSeparator))
	}
	_ = os.Setenv("PATH", joinPath(path, agents, extra))
}

var pathOnce sync.Once

// findTools is setPath, done once however many ask; all wait for it.
func findTools(extra string, allowLoginShell bool) {
	pathOnce.Do(func() { setPath(extra, allowLoginShell) })
}

// shellPath is the PATH the login shell sets up, "" when it does not say
// within a moment.
func shellPath(shell string) string {
	if shell == "" {
		shell = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	const mark = "__versta_path__"
	// env prints it the same in every shell: fish keeps PATH as a list.
	cmd := exec.CommandContext(ctx, shell, "-ilc", "echo "+mark+"; /usr/bin/env")
	cmd.WaitDelay = 200 * time.Millisecond
	out, _ := cmd.Output()
	_, env, ok := strings.Cut(string(out), mark)
	if !ok {
		return "" // the shell's start files may print before, not after
	}
	for line := range strings.Lines(env) {
		if p, ok := strings.CutPrefix(line, "PATH="); ok {
			return strings.TrimSpace(p)
		}
	}
	return ""
}

// joinPath is the folders of the lists, each once, in order.
func joinPath(lists ...string) string {
	var out []string
	for _, l := range lists {
		for _, d := range filepath.SplitList(l) {
			if d != "" && !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	return strings.Join(out, string(os.PathListSeparator))
}
