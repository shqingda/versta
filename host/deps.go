package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// installTimeout is how long installing a folder's dependencies may take.
const installTimeout = 10 * time.Minute

// Install is dependencies being put into a new worktree. Done is closed
// when it ended; Output and Err are set by then.
type Install struct {
	Command string
	Output  string
	Err     error
	Done    chan struct{}
	stop    context.CancelFunc
}

// Stop ends the installation and waits for it.
func (i *Install) Stop() {
	i.stop()
	<-i.Done
}

// installs is how a folder's dependencies are put in place as its lock file
// has them, and the directory they land in.
var installs = []struct{ lock, dir, cmd string }{
	{"bun.lock", "node_modules", "bun install --frozen-lockfile"},
	{"bun.lockb", "node_modules", "bun install --frozen-lockfile"},
	{"pnpm-lock.yaml", "node_modules", "pnpm install --frozen-lockfile"},
	{"yarn.lock", "node_modules", "yarn install --frozen-lockfile"},
	{"package-lock.json", "node_modules", "npm ci"},
	{"uv.lock", ".venv", "uv sync --frozen"},
}

// installCommand is the command that installs what repo has installed into
// tree, "" when there is nothing to do. Installing runs what packages say,
// so only what the user has installed in the repository is installed again.
func installCommand(repo, tree string) string {
	have := func(dir, name string) bool {
		_, err := os.Stat(filepath.Join(dir, name))
		return err == nil
	}
	for _, in := range installs {
		if have(tree, in.lock) && have(repo, in.dir) && !have(tree, in.dir) {
			if in.lock == "yarn.lock" && have(tree, ".yarnrc.yml") {
				return "yarn install --immutable"
			}
			return in.cmd
		}
	}
	return ""
}

// installDeps starts to install the dependencies of the session's new
// worktree, if repo has them.
func (h *Host) installDeps(sessionID, repo, tree string) {
	h.stopInstall(sessionID)
	command := installCommand(repo, tree)
	if command == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	in := &Install{Command: command, Done: make(chan struct{}), stop: cancel}
	h.installing.Store(sessionID, in)
	go func() {
		defer close(in.Done)
		defer cancel()
		in.Output, in.Err = runInstall(ctx, tree, command)
	}()
}

// runInstall runs command in dir with all it starts in a group of its own,
// so that stopping it leaves nothing behind.
func runInstall(ctx context.Context, dir, command string) (string, error) {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "CI=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	var log testLog
	cmd.Stdout, cmd.Stderr = &log, &log
	err := cmd.Run()
	return strings.TrimSpace(string(log)), err
}

// Installing is what is being, or has been, installed for the session's
// worktree and no turn has waited for yet; nil when there is nothing.
func (h *Host) Installing(sessionID string) *Install {
	in, ok := h.installing.LoadAndDelete(sessionID)
	if !ok {
		return nil
	}
	return in.(*Install)
}

func (h *Host) stopInstall(sessionID string) {
	if in := h.Installing(sessionID); in != nil {
		in.Stop()
	}
}
