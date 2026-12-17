package host

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

var githubPR = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+)/pull/([1-9][0-9]*)$`)

// MergePR uses GitHub's conditional merge endpoint. This never checks out
// the base, deletes a branch or schedules an auto-merge.
func MergePR(ctx context.Context, cwd string, p proto.MergePR) error {
	m := githubPR.FindStringSubmatch(p.URL)
	if m == nil || ghRun == nil || (p.Strategy != "merge" && p.Strategy != "squash") || !filepath.IsAbs(cwd) {
		return proto.Errorf("bad_request", "invalid GitHub merge request")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if err := checkPRHead(ctx, cwd, p); err != nil {
		return err
	}
	out, err := ghRun(ctx, cwd, "pr", "view", "--json", "url,state,headRefOid,headRefName")
	var pr struct{ URL, State, HeadRefOid, HeadRefName string }
	if err != nil || json.Unmarshal(out, &pr) != nil || pr.URL != p.URL || pr.State != "OPEN" || pr.HeadRefOid != p.Head || pr.HeadRefName != p.Branch {
		return proto.Errorf("conflict", "cannot verify open PR for this branch and HEAD")
	}
	out, err = ghRun(ctx, cwd, "api", "--hostname", "github.com", "--method", "PUT", "repos/"+m[1]+"/pulls/"+m[2]+"/merge", "-f", "sha="+p.Head, "-f", "merge_method="+p.Strategy)
	var result struct {
		Merged  bool
		Message string
	}
	if err != nil || json.Unmarshal(out, &result) != nil || !result.Merged {
		return proto.Errorf("conflict", "GitHub merge not confirmed: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

func checkPRHead(ctx context.Context, cwd string, p proto.MergePR) error {
	branch, err := gitExec(ctx, cwd, "symbolic-ref", "--short", "HEAD")
	if err != nil || branch != p.Branch {
		return proto.Errorf("conflict", "branch changed")
	}
	head, err := gitExec(ctx, cwd, "rev-parse", "HEAD")
	if err != nil || head != p.Head {
		return proto.Errorf("conflict", "HEAD changed")
	}
	return nil
}

// FinishMergedWorktree only retires this session's clean checkout. Keep
// its branch (especially after squash) and never replay changes locally.
func (h *Host) FinishMergedWorktree(ctx context.Context, x *store.Session, p proto.MergePR) error {
	meta, ok := h.worktreeMetaOf(ctx, x.ID)
	if !ok || x.ID != p.SessionID || meta.Path != x.Cwd || meta.Branch != p.Branch || h.isRunning(x.ID) {
		return proto.Errorf("conflict", "worktree changed or busy")
	}
	if err := checkPRHead(ctx, x.Cwd, p); err != nil {
		return err
	}
	if dirty, _ := onlyInWorktree(ctx, meta); dirty {
		return proto.Errorf("conflict", "worktree contains local changes")
	}
	if out, err := gitExec(ctx, meta.Repo, "worktree", "remove", meta.Path); err != nil {
		return proto.Errorf("conflict", "%s", out)
	}
	_ = os.Remove(filepath.Dir(meta.Path))
	x.Cwd = meta.Repo
	return h.Store.DeleteSetting(ctx, worktreeKey(x.ID))
}
