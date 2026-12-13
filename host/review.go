package host

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func mergeHead(ctx context.Context, dir string) string {
	head, err := gitExec(ctx, dir, "rev-parse", "-q", "--verify", "MERGE_HEAD")
	if err != nil {
		return ""
	}
	return head
}

func checkBranch(ctx context.Context, m worktreeMeta) error {
	if b, err := gitExec(ctx, m.Path, "symbolic-ref", "--short", "HEAD"); err != nil || b != m.Branch {
		return proto.Errorf("conflict", "expected branch %s", m.Branch)
	}
	return nil
}

func conflicts(ctx context.Context, dir string) ([]string, error) {
	b, err := exec.CommandContext(ctx, "git", "-C", dir, "diff", "--name-only", "--diff-filter=U", "-z").Output()
	if err != nil || len(b) == 0 {
		return nil, err
	}
	return strings.Split(string(b[:len(b)-1]), "\x00"), nil
}

// Keep large patches off the bridge. The full tree remains available in the editor.
func previewDiff(ctx context.Context, dir, base string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "diff", "--no-ext-diff", "--no-color", "--stat", "-p", base)
	r, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", err
	}
	const limit = 64 << 10
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	_ = r.Close()
	exit := cmd.Wait()
	if err != nil {
		return "", err
	}
	if len(b) > limit {
		return string(b[:limit]) + "\n…", nil
	}
	return string(b), exit
}

func (h *Host) ReviewWorktrees(ctx context.Context, x store.Session, a proto.WorktreeAction) (proto.WorktreeReview, error) {
	v := proto.WorktreeReview{SessionID: x.ID}
	m, managed := h.worktreeMetaOf(ctx, x.ID)
	repo := m.Repo
	if !managed {
		var err error
		repo, err = gitExec(ctx, x.Cwd, "rev-parse", "--show-toplevel")
		if err != nil {
			return v, err
		}
	}
	ids, err := h.Store.OrphanWorktrees(ctx)
	if err != nil {
		return v, err
	}
	for _, id := range ids {
		old, ok := h.worktreeMetaOf(ctx, id)
		if !ok || old.Repo != repo {
			continue
		}
		dirty, ahead := onlyInWorktree(ctx, old)
		row := proto.Leftover{Branch: old.Branch, Path: old.Path}
		if _, err := os.Stat(old.Path); os.IsNotExist(err) {
			row.Path = ""
		}
		_, merged := gitExec(ctx, repo, "merge-base", "--is-ancestor", old.Branch, "HEAD")
		row.Safe = !dirty && !ahead && merged == nil
		if a.Action == "clean" && a.Target == row.Branch {
			if !row.Safe {
				return v, proto.Errorf("conflict", "worktree still has changes")
			}
			if row.Path != "" {
				if out, err := gitExec(ctx, repo, "worktree", "remove", old.Path); err != nil {
					return v, proto.Errorf("conflict", "%s", out)
				}
			}
			if out, err := gitExec(ctx, repo, "branch", "-d", old.Branch); err != nil {
				return v, proto.Errorf("conflict", "%s", out)
			}
			if err := h.Store.DeleteSetting(ctx, worktreeKey(id)); err != nil {
				return v, err
			}
			continue
		}
		v.Leftovers = append(v.Leftovers, row)
	}
	if !managed {
		return v, nil
	}
	if err := checkBranch(ctx, m); err != nil {
		return v, err
	}
	v.Branch = m.Branch
	local, err := gitExec(ctx, repo, "rev-parse", "HEAD")
	if err != nil {
		return v, err
	}
	v.Local, _ = gitExec(ctx, repo, "rev-parse", "--abbrev-ref", "HEAD")
	git := func(args ...string) error {
		if out, err := gitExec(ctx, m.Path, args...); err != nil {
			return proto.Errorf("conflict", "%s", out)
		}
		return nil
	}
	head := mergeHead(ctx, m.Path)
	if head != "" && head != m.Merge {
		return v, proto.Errorf("conflict", "another merge is in progress")
	}
	switch a.Action {
	case "preview", "clean":
	case "merge":
		if head != "" {
			return v, proto.Errorf("conflict", "merge already started")
		}
		for _, dir := range []string{repo, m.Path} {
			if out, err := gitExec(ctx, dir, "status", "--porcelain", "-uall"); err != nil || out != "" {
				return v, proto.Errorf("conflict", "commit or stash changes in %s first", dir)
			}
		}
		if err := git("merge", "--no-ff", "--no-commit", "--no-autostash", "--no-overwrite-ignore", local); err != nil && mergeHead(ctx, m.Path) != local {
			return v, err
		}
	case "abort", "finish", "session", "local":
		if head == "" {
			return v, proto.Errorf("conflict", "no merge in progress")
		}
		if a.Action == "abort" {
			err = git("merge", "--abort")
		} else if a.Action == "finish" {
			err = git("commit", "--no-edit")
		} else {
			files, e := conflicts(ctx, m.Path)
			if e != nil || !slices.Contains(files, a.Target) {
				return v, proto.Errorf("conflict", "file no longer conflicted")
			}
			side, stage := "--ours", "2"
			if a.Action == "local" {
				side, stage = "--theirs", "3"
			}
			entries, e := gitExec(ctx, m.Path, "--literal-pathspecs", "ls-files", "-u", "--", a.Target)
			if e != nil {
				return v, e
			}
			if !strings.Contains(entries, " "+stage+"\t") {
				err = git("--literal-pathspecs", "rm", "--", a.Target)
			} else if err = git("--literal-pathspecs", "checkout", side, "--", a.Target); err == nil {
				err = git("--literal-pathspecs", "add", "--", a.Target)
			}
		}
		if err != nil {
			return v, err
		}
	default:
		return v, proto.Errorf("bad_request", "unknown worktree action")
	}
	mergedHead := mergeHead(ctx, m.Path)
	if mergedHead != m.Merge {
		m.Merge = mergedHead
		b, _ := json.Marshal(m)
		if err := h.Store.SetSetting(ctx, worktreeKey(x.ID), b); err != nil {
			return v, err
		}
	}
	v.Merging = mergedHead != ""
	base, err := gitExec(ctx, m.Path, "merge-base", local, "HEAD")
	if err != nil {
		return v, err
	}
	tip, err := gitExec(ctx, m.Path, "rev-parse", "HEAD")
	if err != nil {
		return v, err
	}
	v.Diverged = base != local && base != tip
	if v.Merging {
		base = local
		v.Conflicts, err = conflicts(ctx, m.Path)
		if err != nil {
			return v, err
		}
	}
	v.Diff, err = previewDiff(ctx, m.Path, base)
	return v, err
}
