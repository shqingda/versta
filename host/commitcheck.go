package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

// testCommit runs only a user-requested command, against the exact revision
// shown in the inspector. Uncommitted files stay outside the test checkout.
func testCommit(ctx context.Context, q proto.CommitTest) (proto.TestResult, error) {
	r := proto.TestResult{Head: q.Head, Command: q.Command}
	if !filepath.IsAbs(q.Cwd) || strings.TrimSpace(q.Command) == "" {
		return r, proto.Errorf("bad_request", "missing project or command")
	}
	if head, err := gitExec(ctx, q.Cwd, "rev-parse", "HEAD"); err != nil || head != q.Head {
		return r, proto.Errorf("conflict", "HEAD changed")
	}
	tmp, err := os.MkdirTemp("", "versta-test-*")
	if err != nil {
		return r, err
	}
	defer os.RemoveAll(tmp)
	tree := filepath.Join(tmp, "checkout")
	run, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	if out, err := gitExec(run, q.Cwd, "worktree", "add", "--detach", tree, q.Head); err != nil {
		return r, proto.Errorf("internal", "%s", out)
	}
	defer gitExec(context.WithoutCancel(ctx), q.Cwd, "worktree", "remove", "--force", tree)
	if top, err := gitExec(run, q.Cwd, "rev-parse", "--show-toplevel"); err == nil {
		copyWorktreeIncludes(run, top, tree)
		if install := installCommand(top, tree); install != "" {
			if out, err := runInstall(run, tree, install); err != nil {
				r.Output = strings.TrimSpace(install + "\n" + out + "\n" + err.Error())
				return r, nil
			}
		}
	}
	cmd := exec.CommandContext(run, "/bin/sh", "-c", q.Command)
	cmd.Dir = tree
	cmd.WaitDelay = time.Second
	var log testLog
	cmd.Stdout, cmd.Stderr = &log, &log
	err = cmd.Run()
	r.Passed = err == nil
	r.Output = strings.TrimSpace(string(log))
	if err != nil {
		r.Output = strings.TrimSpace(r.Output + "\n" + err.Error())
	}
	return r, nil
}

type testLog []byte

func (l *testLog) Write(p []byte) (int, error) {
	*l = append(*l, p...)
	if len(*l) > 16384 {
		*l = (*l)[len(*l)-16384:]
	}
	return len(p), nil
}
