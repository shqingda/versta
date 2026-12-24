package host

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/versta/host/store"
	ws "github.com/shqingda/versta/host/workspace"
	"github.com/shqingda/versta/proto"
)

type worktreeMeta struct {
	Merge  string `json:"merge,omitempty"`
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Branch string `json:"branch"`
	// Base is the branch the worktree was made from.
	Base string `json:"base,omitempty"`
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

// WorktreeRepo 返回会话工作树所属的原仓库。没有工作树时 ok 为 false。
func (h *Host) WorktreeRepo(ctx context.Context, sessionID string) (repo string, ok bool) {
	meta, ok := h.worktreeMetaOf(ctx, sessionID)
	return meta.Repo, ok
}

func (h *Host) worktreeBase(ctx context.Context, sessionID string) string {
	meta, _ := h.worktreeMetaOf(ctx, sessionID)
	return meta.Base
}

// StartWorktreeFrom has the worktree of a session not yet begun start from
// another branch, leaving the repository's own folder as it is.
func (h *Host) StartWorktreeFrom(ctx context.Context, x *store.Session, base string) error {
	meta, ok := h.worktreeMetaOf(ctx, x.ID)
	if !ok || h.hasStarted(ctx, x.ID) {
		return proto.Errorf("bad_request", "only a new session's worktree can start from another branch")
	}
	if base == meta.Base {
		return nil
	}
	if _, err := gitExec(ctx, meta.Repo, "rev-parse", "--verify", "-q", "refs/heads/"+base); err != nil {
		return proto.Errorf("not_found", "no branch %s", base)
	}
	h.stopInstall(x.ID)
	if dirty, ahead := onlyInWorktree(ctx, meta); dirty || ahead {
		return proto.Errorf("conflict", "worktree still has changes")
	}
	if out, err := gitExec(ctx, meta.Path, "checkout", "--no-track", "-B", meta.Branch, "refs/heads/"+base); err != nil {
		return proto.Errorf("internal", "git checkout: %s", out)
	}
	meta.Base = base
	b, _ := json.Marshal(meta)
	if err := h.Store.SetSetting(ctx, worktreeKey(x.ID), b); err != nil {
		return err
	}
	h.installDeps(x.ID, meta.Repo, meta.Path)
	return nil
}

func (h *Host) hasStarted(ctx context.Context, sessionID string) bool {
	evs, err := h.Store.Events(ctx, sessionID, 0, 1, proto.EventTurnStart)
	return err == nil && len(evs) > 0
}

func (h *Host) isRunning(sessionID string) bool { return h.Running != nil && h.Running(sessionID) }

// EnableWorktree 为会话创建独立工作树。已有回合的会话还要复制未提交的改动。
// 先保存工作树信息，再更新 x.Cwd，由调用方持久化会话。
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

	// 只回滚本次成功创建的工作树和分支。清理失败时仍将原始错误交给调用方。
	rollback := func() {
		_, _ = gitExec(ctx, repoTop, "worktree", "remove", "--force", wtPath)
		_, _ = gitExec(ctx, repoTop, "branch", "-D", branch)
		_ = os.Remove(wtBase)
	}
	copyWorktreeIncludes(ctx, repoTop, wtPath)
	if started {
		if err := migrateWorkingTree(ctx, repoTop, wtPath); err != nil {
			rollback()
			return err
		}
	}
	base, _ := gitExec(ctx, repoTop, "symbolic-ref", "--short", "-q", "HEAD")
	meta := worktreeMeta{Repo: repoTop, Path: wtPath, Branch: branch, Base: base}
	b, _ := json.Marshal(meta)
	if err := h.Store.SetSetting(ctx, worktreeKey(x.ID), b); err != nil {
		rollback()
		return err
	}
	x.Cwd = wtPath
	h.installDeps(x.ID, repoTop, wtPath)
	return nil
}

// DisableWorktree 处理两种退出方式。主动切回本地时先把工作交还原仓库，
// 删除会话时保留仍有独有改动的目录或分支。
func (h *Host) DisableWorktree(ctx context.Context, x *store.Session, restoreCwd bool) error {
	meta, ok := h.worktreeMetaOf(ctx, x.ID)
	if !ok {
		return nil
	}
	h.stopInstall(x.ID)
	dirty, ahead := onlyInWorktree(ctx, meta)
	if restoreCwd && !dirty && !ahead && !h.hasStarted(ctx, x.ID) {
		restoreCwd = false // nothing was done in it, so nothing to hand over
		x.Cwd = meta.Repo
	}
	if restoreCwd {
		dirty, ahead = false, false
		if h.isRunning(x.ID) {
			return proto.Errorf("bad_request", "cannot hand off to local while a turn is running")
		}
		if err := handoffWorktreeToLocal(ctx, meta); err != nil {
			return err
		}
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
			// All it has is in other branches too, though HEAD may not be one.
			del := "-D"
			if restoreCwd {
				del = "-d"
			}
			if out, err := gitExec(ctx, meta.Repo, "branch", del, meta.Branch); err != nil && !restoreCwd {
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

// onlyInWorktree 分别判断目录和分支能否清理。dirty 表示要保留目录，
// ahead 表示要保留分支。Git 无法确认改动已有其他引用时，按保留处理。
func onlyInWorktree(ctx context.Context, meta worktreeMeta) (dirty, ahead bool) {
	if _, err := os.Stat(meta.Path); err == nil {
		out, err := gitExec(ctx, meta.Path, "status", "--porcelain", "-uall")
		ignored, ignoredErr := uniqueIgnored(ctx, meta)
		dirty = err != nil || out != "" || ignoredErr != nil || ignored != "" || checkBranch(ctx, meta) != nil || mergeHead(ctx, meta.Path) != ""
		// 用户可能已切换分支或分离 HEAD，所以还要检查当前提交。
		if out, err := gitExec(ctx, meta.Path, "rev-list", "--count", "HEAD", "--not", "--exclude="+meta.Branch, "--branches", "--remotes", "--tags"); err != nil || out != "0" {
			head, _ := gitExec(ctx, meta.Path, "rev-parse", "--abbrev-ref", "HEAD")
			ahead = true
			dirty = dirty || head != meta.Branch // 删除目录可能丢失当前提交的唯一入口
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

// uniqueIgnored 返回一个只存在于工作树里的被忽略文件，没有时为空。
// 依赖和构建产物能重新生成，和原仓库相同的文件（多半来自 .worktreeinclude）也不算。
func uniqueIgnored(ctx context.Context, meta worktreeMeta) (string, error) {
	out, err := gitCommand(ctx, meta.Path, "ls-files", "--others", "--ignored", "--exclude-standard", "--directory", "-z").Output()
	if err != nil {
		return "", err
	}
	for _, rel := range strings.Split(string(out), "\x00") {
		if rel == "" {
			continue
		}
		found := ""
		err := filepath.WalkDir(filepath.Join(meta.Path, rel), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			inside, err := filepath.Rel(meta.Path, p)
			if err != nil {
				return err
			}
			switch {
			case slices.ContainsFunc(strings.Split(inside, string(filepath.Separator)), ws.Generated):
				if d.IsDir() {
					return fs.SkipDir
				}
			case d.IsDir() || sameFile(p, filepath.Join(meta.Repo, inside), d.Type()):
			default:
				found = inside
				return fs.SkipAll
			}
			return nil
		})
		if err != nil || found != "" {
			return found, err
		}
	}
	return "", nil
}

// sameFile tells whether two files, a of type kind, hold the same.
func sameFile(a, b string, kind fs.FileMode) bool {
	if kind&fs.ModeSymlink != 0 {
		x, errA := os.Readlink(a)
		y, errB := os.Readlink(b)
		return errA == nil && errB == nil && x == y
	}
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	if errA != nil || errB != nil || !x.Mode().IsRegular() || !y.Mode().IsRegular() || x.Size() != y.Size() {
		return false
	}
	f, errA := os.Open(a)
	if errA != nil {
		return false
	}
	defer f.Close()
	g, errB := os.Open(b)
	if errB != nil {
		return false
	}
	defer g.Close()
	p, q := make([]byte, 64<<10), make([]byte, 64<<10)
	for {
		n, errA := io.ReadFull(f, p)
		m, errB := io.ReadFull(g, q)
		if !bytes.Equal(p[:n], q[:m]) {
			return false
		}
		if errA != nil || errB != nil {
			return (errA == io.EOF || errA == io.ErrUnexpectedEOF) && errA == errB
		}
	}
}

// copyWorktreeIncludes 沿用 Codex / Claude Code 的 .worktreeinclude 约定，
// 从原仓库复制被忽略、又和其中规则匹配的文件。规则的写法和 .gitignore 一样，
// 交给 Git 解释。
func copyWorktreeIncludes(ctx context.Context, repoTop, wtPath string) {
	list := filepath.Join(repoTop, ".worktreeinclude")
	if _, err := os.Stat(list); err != nil {
		return
	}
	found := func(args ...string) []string {
		out, err := gitCommand(ctx, repoTop, append([]string{"ls-files", "-z", "--others"}, args...)...).Output()
		if err != nil {
			return nil
		}
		return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	}
	for _, rel := range found("--ignored", "--exclude-from="+list) {
		if rel != "" && !strings.HasSuffix(rel, "/") { // a repository of its own
			_ = copyTree(filepath.Join(repoTop, rel), filepath.Join(wtPath, rel))
		}
	}
}

// copyTree 递归复制文件或目录，跳过符号链接。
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

// Copy the index and working files separately. A single diff against HEAD
// loses staged content when the same file was edited again after staging.
func migrateWorkingTree(ctx context.Context, srcDir, dstDir string) error {
	for _, staged := range []bool{true, false} {
		diffArgs := []string{"diff", "--binary", "--no-ext-diff", "--no-textconv", "--no-color"}
		applyArgs := []string{"apply", "--whitespace=nowarn"}
		if staged {
			diffArgs = append(diffArgs, "--cached", "HEAD")
			applyArgs = append(applyArgs, "--index")
		}
		patch, err := gitCommand(ctx, srcDir, diffArgs...).Output()
		if err != nil {
			return fmt.Errorf("git diff failed during handoff: %w", err)
		}
		if len(patch) == 0 {
			continue
		}
		apply := gitCommand(ctx, dstDir, append(applyArgs, "-")...)
		apply.Stdin = bytes.NewReader(patch)
		if out, err := apply.CombinedOutput(); err != nil {
			return proto.Errorf("conflict", "handoff diff apply failed: %s", strings.TrimSpace(string(out)))
		}
	}
	untracked, err := gitCommand(ctx, srcDir, "ls-files", "--others", "--exclude-standard", "-z").Output()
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
			if info, err := os.Lstat(dst); err == nil && sameFile(src, dst, info.Mode().Type()) {
				continue // .worktreeinclude brought it
			} else if !os.IsNotExist(err) {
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

// handoffWorktreeToLocal 只允许快进合并。原仓库已有改动时，避免把两边的工作混在一起。
func handoffWorktreeToLocal(ctx context.Context, meta worktreeMeta) error {
	if err := checkBranch(ctx, meta); err != nil {
		return err
	}
	if mergeHead(ctx, meta.Path) != "" || mergeHead(ctx, meta.Repo) != "" {
		return proto.Errorf("conflict", "finish or abort the merge first")
	}
	// Forced removal after handoff would discard ignored files, which are
	// deliberately excluded from migration. Check before changing local HEAD.
	ignored, err := uniqueIgnored(ctx, meta)
	if err != nil {
		return err
	}
	if ignored != "" {
		return proto.Errorf("conflict", "worktree contains ignored files: %s", ignored)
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
