package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

type worktreeMeta struct {
	Merge  string `json:"merge,omitempty"`
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
}

func worktreeKey(sessionID string) string { return "worktree:" + sessionID }

func (h *Host) worktreeDir() string {
	if h.WorktreeDir != "" {
		return h.WorktreeDir
	}
	return filepath.Join(os.TempDir(), "versta-worktrees")
}

func (h *Host) worktreeMetaOf(ctx context.Context, sessionID string) (worktreeMeta, bool) {
	b, err := h.Store.Setting(ctx, worktreeKey(sessionID))
	if err != nil || len(b) == 0 {
		return worktreeMeta{}, false
	}
	var meta worktreeMeta
	if json.Unmarshal(b, &meta) != nil || meta.Path == "" || meta.Repo == "" {
		return worktreeMeta{}, false
	}
	return meta, true
}

// WorktreeRepo is the repository a session's worktree was made from; ok is
// false for a session that has none.
func (h *Host) WorktreeRepo(ctx context.Context, sessionID string) (repo string, ok bool) {
	meta, ok := h.worktreeMetaOf(ctx, sessionID)
	return meta.Repo, ok
}

func gitExec(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "--no-optional-locks"}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (h *Host) hasStarted(ctx context.Context, sessionID string) bool {
	evs, err := h.Store.Events(ctx, sessionID, 0, 1, proto.EventTurnStart)
	return err == nil && len(evs) > 0
}

func (h *Host) isRunning(sessionID string) bool { return h.Running != nil && h.Running(sessionID) }

// EnableWorktree moves a session into a git worktree of its own, with what
// is not committed if it has started; it changes x.Cwd, for the caller to keep.
func (h *Host) EnableWorktree(ctx context.Context, x *store.Session) error {
	if _, ok := h.worktreeMetaOf(ctx, x.ID); ok {
		return nil
	}
	started := h.hasStarted(ctx, x.ID)
	if started && h.isRunning(x.ID) {
		return proto.Errorf("bad_request", "cannot hand off to worktree while a turn is running")
	}
	repoTop, err := gitExec(ctx, x.Cwd, "rev-parse", "--show-toplevel")
	if err != nil || repoTop == "" {
		return proto.Errorf("bad_request", "not in a git repository")
	}
	if _, err := gitExec(ctx, repoTop, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		return proto.Errorf("bad_request", "repository has no commits yet")
	}
	idPrefix := x.ID
	if len(idPrefix) > 12 {
		idPrefix = idPrefix[:12]
	}
	brSuffix := x.ID
	if len(brSuffix) > 8 {
		brSuffix = brSuffix[:8]
	}
	wtBase := filepath.Join(h.worktreeDir(), idPrefix)
	wtPath := filepath.Join(wtBase, filepath.Base(repoTop))
	branch := "versta/" + brSuffix
	if err := os.MkdirAll(wtBase, 0o755); err != nil {
		return err
	}
	if out, err := gitExec(ctx, repoTop, "worktree", "add", "-b", branch, wtPath, "HEAD"); err != nil {
		_ = os.Remove(wtBase)
		return proto.Errorf("internal", "git worktree add: %s", out)
	}
	copyWorktreeIncludes(repoTop, wtPath)
	if started {
		if err := migrateWorkingTree(ctx, repoTop, wtPath); err != nil {
			_, _ = gitExec(ctx, repoTop, "worktree", "remove", "--force", wtPath)
			_, _ = gitExec(ctx, repoTop, "branch", "-D", branch)
			_ = os.Remove(wtBase)
			return err
		}
	}
	meta := worktreeMeta{Repo: repoTop, Path: wtPath, Branch: branch}
	b, _ := json.Marshal(meta)
	if err := h.Store.SetSetting(ctx, worktreeKey(x.ID), b); err != nil {
		_, _ = gitExec(ctx, repoTop, "worktree", "remove", "--force", wtPath)
		_, _ = gitExec(ctx, repoTop, "branch", "-D", branch)
		_ = os.Remove(wtBase)
		return err
	}
	x.Cwd = wtPath
	return nil
}

// DisableWorktree removes a session's worktree. With restoreCwd its work
// goes back to the repository first, and x.Cwd with it. Without, work found
// nowhere else stays: the folder with changes that are not committed, the
// branch with commits that are on no other.
func (h *Host) DisableWorktree(ctx context.Context, x *store.Session, restoreCwd bool) error {
	meta, ok := h.worktreeMetaOf(ctx, x.ID)
	if !ok {
		return nil
	}
	dirty, ahead := false, false
	if restoreCwd {
		if h.isRunning(x.ID) {
			return proto.Errorf("bad_request", "cannot hand off to local while a turn is running")
		}
		if err := handoffWorktreeToLocal(ctx, meta); err != nil {
			return err
		}
	} else {
		dirty, ahead = onlyInWorktree(ctx, meta)
	}
	if !dirty {
		args := []string{"worktree", "remove"}
		if restoreCwd {
			args = append(args, "--force")
		}
		if out, err := gitExec(ctx, meta.Repo, append(args, meta.Path)...); err != nil {
			return proto.Errorf("conflict", "%s", out)
		}
		_ = os.Remove(filepath.Dir(meta.Path))
		if !ahead {
			if out, err := gitExec(ctx, meta.Repo, "branch", "-d", meta.Branch); err != nil && !restoreCwd {
				return proto.Errorf("conflict", "%s", out)
			}
		}
	}
	if restoreCwd || (!dirty && !ahead) {
		_ = h.Store.DeleteSetting(ctx, worktreeKey(x.ID))
	}
	if restoreCwd {
		x.Cwd = meta.Repo
	}
	return nil
}

// onlyInWorktree tells whether the worktree has changes that are not
// committed, and commits that no other branch, remote or tag has. What git
// cannot tell counts as work.
func onlyInWorktree(ctx context.Context, meta worktreeMeta) (dirty, ahead bool) {
	if _, err := os.Stat(meta.Path); err == nil {
		out, err := gitExec(ctx, meta.Path, "status", "--porcelain", "--ignored", "-uall")
		dirty = err != nil || out != "" || checkBranch(ctx, meta) != nil || mergeHead(ctx, meta.Path) != ""
		// The session may have left its branch, or be on none.
		if out, err := gitExec(ctx, meta.Path, "rev-list", "--count", "HEAD", "--not", "--exclude="+meta.Branch, "--branches", "--remotes", "--tags"); err != nil || out != "0" {
			head, _ := gitExec(ctx, meta.Path, "rev-parse", "--abbrev-ref", "HEAD")
			ahead = true
			dirty = dirty || head != meta.Branch // commits only this folder leads to
		}
	}
	if meta.Branch == "" {
		return dirty, ahead
	}
	if _, err := gitExec(ctx, meta.Repo, "rev-parse", "--verify", "-q", "refs/heads/"+meta.Branch); err == nil {
		out, err := gitExec(ctx, meta.Repo, "rev-list", "--count", "refs/heads/"+meta.Branch, "--not", "--exclude="+meta.Branch, "--branches", "--remotes", "--tags")
		ahead = ahead || err != nil || out != "0"
	}
	return dirty, ahead
}

// copyWorktreeIncludes copies files matched by .worktreeinclude in repoTop
// into wtPath, following Codex / Claude Code convention.
func copyWorktreeIncludes(repoTop, wtPath string) {
	b, err := os.ReadFile(filepath.Join(repoTop, ".worktreeinclude"))
	if err != nil {
		return
	}
	for _, raw := range strings.Split(string(b), "\n") {
		pat := strings.TrimSpace(raw)
		if pat == "" || strings.HasPrefix(pat, "#") {
			continue
		}
		pat = strings.TrimPrefix(pat, "/")
		matches, err := filepath.Glob(filepath.Join(repoTop, pat))
		if err != nil || len(matches) == 0 {
			p := filepath.Join(repoTop, pat)
			if _, statErr := os.Lstat(p); statErr == nil {
				matches = []string{p}
			}
		}
		for _, src := range matches {
			rel, err := filepath.Rel(repoTop, src)
			if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				continue
			}
			_ = copyTree(src, filepath.Join(wtPath, rel))
		}
	}
}

// copyTree copies a file or folder, leaving out symbolic links.
func copyTree(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if info.IsDir() {
		return filepath.WalkDir(src, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || d.Type()&os.ModeSymlink != 0 {
				return nil
			}
			rel, err := filepath.Rel(src, p)
			if err != nil {
				return nil
			}
			target := filepath.Join(dst, rel)
			if d.IsDir() {
				return os.MkdirAll(target, 0o755)
			}
			fi, err := d.Info()
			if err != nil {
				return nil
			}
			return copySingleFile(p, target, fi.Mode())
		})
	}
	return copySingleFile(src, dst, info.Mode())
}

func copySingleFile(src, dst string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode.Perm())
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// migrateWorkingTree copies uncommitted tracked diffs and untracked non-ignored
// files from srcDir into dstDir so an active session can hand off cleanly.
func migrateWorkingTree(ctx context.Context, srcDir, dstDir string) error {
	diffCmd := exec.CommandContext(ctx, "git", "-C", srcDir, "--no-optional-locks", "diff", "--binary", "HEAD")
	diffOut, err := diffCmd.Output()
	if err != nil {
		return fmt.Errorf("git diff failed during handoff: %w", err)
	}
	if len(bytes.TrimSpace(diffOut)) > 0 {
		apply := exec.CommandContext(ctx, "git", "-C", dstDir, "--no-optional-locks", "apply", "--whitespace=nowarn", "-")
		apply.Stdin = bytes.NewReader(diffOut)
		if out, err := apply.CombinedOutput(); err != nil {
			return proto.Errorf("conflict", "handoff diff apply failed: %s", strings.TrimSpace(string(out)))
		}
	}
	untracked, err := exec.CommandContext(ctx, "git", "-C", srcDir, "--no-optional-locks", "ls-files", "--others", "--exclude-standard", "-z").Output()
	if err != nil {
		return fmt.Errorf("git ls-files failed during handoff: %w", err)
	}
	if len(untracked) > 0 {
		for _, rec := range strings.Split(string(untracked), "\x00") {
			if rec == "" {
				continue
			}
			src := filepath.Join(srcDir, rec)
			dst := filepath.Join(dstDir, rec)
			if _, err := os.Lstat(dst); !os.IsNotExist(err) {
				return proto.Errorf("conflict", "destination exists: %s", rec)
			}
			if info, err := os.Lstat(src); err != nil || !info.Mode().IsRegular() {
				return proto.Errorf("conflict", "commit %s before handoff", rec)
			}
			if err := copyTree(src, dst); err != nil {
				return err
			}
		}
	}
	return nil
}

func handoffWorktreeToLocal(ctx context.Context, meta worktreeMeta) error {
	if err := checkBranch(ctx, meta); err != nil {
		return err
	}
	if mergeHead(ctx, meta.Path) != "" || mergeHead(ctx, meta.Repo) != "" {
		return proto.Errorf("conflict", "finish or abort the merge first")
	}
	status, err := gitExec(ctx, meta.Repo, "status", "--porcelain", "-uall")
	if err != nil {
		return err
	}
	wtStatus, err := gitExec(ctx, meta.Path, "status", "--porcelain", "-uall")
	if err != nil {
		return err
	}
	ahead, err := gitExec(ctx, meta.Repo, "rev-list", "--count", "HEAD.."+meta.Branch)
	if err != nil {
		return err
	}
	if status != "" && (wtStatus != "" || ahead != "0") {
		return proto.Errorf("conflict", "local repository has uncommitted changes; commit or stash them before handing off from worktree")
	}
	if ahead != "0" {
		if out, err := gitExec(ctx, meta.Repo, "merge", "--ff-only", "--no-overwrite-ignore", meta.Branch); err != nil {
			return proto.Errorf("conflict", "handoff merge failed: %s", out)
		}
	}
	return migrateWorkingTree(ctx, meta.Path, meta.Repo)
}
