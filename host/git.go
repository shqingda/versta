package host

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	ws "github.com/shqingda/versta/host/workspace"
	"github.com/shqingda/versta/proto"
)

var ghRun = defaultGH

func defaultGH(ctx context.Context, cwd string, args ...string) ([]byte, error) {
	if os.Getenv("VERSTA_DEMO") != "" {
		return nil, errors.New("gh is disabled in demo mode")
	}
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Dir = cwd
	return cmd.CombinedOutput()
}

// gitCommand 统一指定工作目录，避免后台读取状态时争用 Git 的可选锁。
func gitCommand(ctx context.Context, cwd string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "git", append([]string{"-C", cwd, "--no-optional-locks"}, args...)...)
}

// gitExec 用于读取单个值或报告命令错误，保留标准错误中的 Git 诊断。
func gitExec(ctx context.Context, cwd string, args ...string) (string, error) {
	out, err := gitCommand(ctx, cwd, args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// gitOut 只读原始标准输出。porcelain 状态行的前导空格代表索引状态，不能裁剪。
func gitOut(ctx context.Context, cwd string, args ...string) string {
	out, _ := gitCommand(ctx, cwd, args...).Output()
	return string(out)
}

// workspace 也由后台自动调用，只能读取本地状态，不得启动 gh。
// workspace 读取分支和未提交的改动。目录不在仓库内或找不到 Git 时，分支为空。
func workspace(ctx context.Context, cwd string) (proto.Workspace, error) {
	if !filepath.IsAbs(cwd) {
		return proto.Workspace{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	all := ctx
	ctx, cancel := context.WithTimeout(ctx, workspaceWait)
	defer cancel()
	var w proto.Workspace
	// What was not read in time must not pass for a clean folder.
	late := func() error {
		if ctx.Err() == nil {
			return nil
		}
		return proto.Errorf("timeout", "reading the repository took too long")
	}
	recent := func() {
		ctx, cancel := context.WithTimeout(all, 2*time.Second)
		defer cancel()
		w.Recent = recentFiles(ctx, cwd, overviewLen)
	}
	if b, err := gitExec(ctx, cwd, "symbolic-ref", "--short", "-q", "HEAD"); err == nil {
		w.Branch = b
	} else if b, err := gitExec(ctx, cwd, "rev-parse", "--short", "HEAD"); err == nil {
		w.Branch = b
	} else {
		recent()
		return w, late()
	}
	top, err := repoTop(ctx, cwd)
	if err != nil {
		recent()
		return w, late()
	}
	counts := numstat(ctx, cwd, "HEAD")
	fresh := map[string]lines{} // those not tracked
	status := gitOut(ctx, cwd, "status", "--porcelain=v1", "-z", "--no-renames", "--untracked-files=all")
	for _, rec := range strings.Split(status, "\x00") {
		if len(rec) < 4 {
			continue
		}
		rel := rec[3:]
		f := proto.ChangeFile{Path: filepath.Join(top, rel), Staged: rec[0] != ' ' && rec[0] != '?'}
		if rec[:2] == "??" {
			fresh[rel] = countLines(f.Path)
			f.Added, f.Binary = fresh[rel].added, fresh[rel].binary
		} else {
			n := counts[rel]
			f.Added, f.Removed, f.Binary = n.added, n.removed, n.binary
		}
		w.Files = append(w.Files, f)
		w.Added += f.Added
		w.Removed += f.Removed
	}
	w.Dirty = len(w.Files) > 0
	sort.Slice(w.Files, func(i, j int) bool { return w.Files[i].Path < w.Files[j].Path })
	if commit, name := branchBase(ctx, cwd); commit != "" {
		w.Base = name
		for rel, n := range numstat(ctx, cwd, commit) {
			w.BaseFiles = append(w.BaseFiles, proto.ChangeFile{Path: filepath.Join(top, rel), Added: n.added, Removed: n.removed, Binary: n.binary})
		}
		for rel, n := range fresh {
			w.BaseFiles = append(w.BaseFiles, proto.ChangeFile{Path: filepath.Join(top, rel), Added: n.added, Binary: n.binary})
		}
		sort.Slice(w.BaseFiles, func(i, j int) bool { return w.BaseFiles[i].Path < w.BaseFiles[j].Path })
	}
	w.Branches = localBranches(ctx, cwd)
	w.Ahead = aheadCount(ctx, cwd, w.Branch, w.Base)
	if head, err := gitExec(ctx, cwd, "rev-parse", "--verify", "HEAD"); err == nil {
		w.Head = head
	}
	w.Commits = recentCommits(ctx, cwd, overviewLen)
	if err := late(); err != nil {
		return proto.Workspace{}, err
	}
	recent()
	return w, nil
}

// workspaceWait bounds reading a folder; a large repository on a cold disk
// takes several seconds.
var workspaceWait = 20 * time.Second

// overviewLen is how many commits and files an empty session lists.
const overviewLen = 2

// recentCommits are HEAD's latest n commits, newest first; none on a
// branch not yet born.
func recentCommits(ctx context.Context, cwd string, n int) []proto.CommitSummary {
	out := gitOut(ctx, cwd, "log", "-n", strconv.Itoa(n), "--format=%h%x00%ct%x00%s%x00", "HEAD")
	f := strings.Split(out, "\x00")
	var commits []proto.CommitSummary
	for i := 0; i+2 < len(f); i += 3 {
		hash := strings.TrimSpace(f[i])
		if hash == "" {
			continue
		}
		t, _ := strconv.ParseInt(f[i+1], 10, 64)
		commits = append(commits, proto.CommitSummary{Hash: hash, Time: t, Subject: f[i+2]})
	}
	return commits
}

// recentFiles are the n files of the folder last changed on disk, newest
// first: of those git tracks or would track in a repository, else of
// those outside folders of dependencies and builds. Secrets are left out.
func recentFiles(ctx context.Context, cwd string, n int) []proto.RecentFile {
	var recent []proto.RecentFile
	for _, rel := range ws.Files(ctx, cwd) {
		if ws.Sensitive(rel) {
			continue
		}
		abs := filepath.Join(cwd, rel)
		info, err := os.Stat(abs)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		recent = append(recent, proto.RecentFile{Path: abs, Time: info.ModTime().Unix()})
	}
	sort.SliceStable(recent, func(i, j int) bool { return recent[i].Time > recent[j].Time })
	return recent[:min(len(recent), n)]
}

func localBranches(ctx context.Context, cwd string) []string {
	out := gitOut(ctx, cwd, "for-each-ref", "--format=%(refname:short)", "refs/heads/")
	var branches []string
	for _, line := range strings.Split(out, "\n") {
		if br := strings.TrimSpace(line); br != "" {
			branches = append(branches, br)
		}
	}
	return branches
}

func aheadCount(ctx context.Context, cwd, branch, base string) int {
	if cnt, err := gitExec(ctx, cwd, "rev-list", "--count", "@{u}..HEAD"); err == nil {
		if n, err := strconv.Atoi(cnt); err == nil {
			return n
		}
	}
	if commit, name := branchBase(ctx, cwd); commit != "" && branch != "" && branch != name && branch != base {
		if cnt, err := gitExec(ctx, cwd, "rev-list", "--count", commit+"..HEAD"); err == nil {
			if n, err := strconv.Atoi(cnt); err == nil {
				return n
			}
		}
	}
	return 0
}

// readPR is the branch's pull request, or why there is none to show:
// proto.PRNone, proto.PRNoGH or what gh said.
func readPR(ctx context.Context, cwd, branch, base string) (*proto.PullRequest, string) {
	if ghRun == nil || branch == "" || branch == base {
		return nil, proto.PRNone
	}
	remote, err := gitExec(ctx, cwd, "remote", "get-url", "origin")
	if err != nil || remote == "" {
		return nil, proto.PRNone
	}
	ghCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	out, err := ghRun(ghCtx, cwd, "pr", "view", "--json", "number,title,url,state,statusCheckRollup")
	if err != nil {
		said, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
		switch {
		case errors.Is(err, exec.ErrNotFound):
			return nil, proto.PRNoGH
		case strings.Contains(said, "no pull requests found"):
			return nil, proto.PRNone
		case ghCtx.Err() != nil:
			return nil, "timed out"
		case said == "":
			return nil, err.Error()
		}
		return nil, said
	}
	var raw struct {
		Number int    `json:"number"`
		Title  string `json:"title"`
		URL    string `json:"url"`
		State  string `json:"state"`
		Checks []struct {
			State      string `json:"state"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"statusCheckRollup"`
	}
	if json.Unmarshal(out, &raw) != nil || raw.Number == 0 || raw.URL == "" {
		return nil, proto.PRNone
	}
	var hasFail, hasPending, hasPass bool
	for _, ch := range raw.Checks {
		c := strings.ToUpper(ch.Conclusion)
		st := strings.ToUpper(ch.Status)
		s := strings.ToUpper(ch.State)
		switch {
		case c == "FAILURE" || c == "ERROR" || c == "TIMED_OUT" || c == "CANCELLED" || c == "STARTUP_FAILURE" || c == "ACTION_REQUIRED" ||
			s == "FAILURE" || s == "ERROR":
			hasFail = true
		case st == "PENDING" || st == "IN_PROGRESS" || st == "QUEUED" || st == "WAITING" || st == "REQUESTED" ||
			s == "PENDING" || s == "EXPECTED":
			hasPending = true
		case c == "SUCCESS" || c == "NEUTRAL" || c == "SKIPPED" || s == "SUCCESS":
			hasPass = true
		}
	}
	checks := ""
	switch {
	case hasFail:
		checks = "fail"
	case hasPending:
		checks = "pending"
	case hasPass:
		checks = "pass"
	}
	return &proto.PullRequest{
		Number: raw.Number,
		Title:  raw.Title,
		URL:    raw.URL,
		State:  strings.ToLower(raw.State),
		Checks: checks,
	}, ""
}

// lines is how many a file gained and lost; a binary file has none.
type lines struct {
	added, removed int
	binary         bool
}

// numstat counts the lines each tracked file gained and lost since a
// commit, on disk, by its path in the repository.
func numstat(ctx context.Context, cwd, since string) map[string]lines {
	counts := map[string]lines{}
	stat := gitOut(ctx, cwd, "diff", since, "--numstat", "--no-renames", "-z")
	for _, rec := range strings.Split(stat, "\x00") {
		f := strings.SplitN(rec, "\t", 3)
		if len(f) < 3 {
			continue
		}
		add, err := strconv.Atoi(f[0]) // "-" for a binary file
		del, _ := strconv.Atoi(f[1])
		counts[f[2]] = lines{add, del, err != nil}
	}
	return counts
}

// countLines counts a file's lines without keeping it in memory, and only
// looks at the start of one that is binary.
func countLines(path string) lines {
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
		return lines{}
	}
	f, err := os.Open(path)
	if err != nil {
		return lines{}
	}
	defer f.Close()
	var n lines
	last := byte('\n')
	buf := make([]byte, 32<<10)
	for first := true; ; first = false {
		k, err := f.Read(buf)
		if first && bytes.IndexByte(buf[:min(k, binaryHead)], 0) >= 0 {
			return lines{binary: true}
		}
		if k > 0 {
			n.added += bytes.Count(buf[:k], []byte("\n"))
			last = buf[k-1]
		}
		if err != nil {
			break
		}
	}
	if last != '\n' {
		n.added++
	}
	return n
}

const (
	// binaryHead is how much of a file is searched for a zero byte, as git
	// does, to tell whether it is binary.
	binaryHead = 8000
	// maxDiffBytes bounds a file whose change is shown.
	maxDiffBytes = 2 << 20
)

// TextDiff is a file's change for showing: without its texts when they are
// not text, or too long. A side that has no such file is nil.
func TextDiff(path string, before, after *string) proto.ChangeDiff {
	d := proto.ChangeDiff{Path: path, Before: before, After: after}
	for _, s := range []*string{before, after} {
		if s == nil {
			continue
		}
		d.Large = d.Large || len(*s) > maxDiffBytes
		d.Binary = d.Binary || strings.IndexByte((*s)[:min(len(*s), binaryHead)], 0) >= 0 || len(*s) <= maxDiffBytes && !utf8.ValidString(*s)
	}
	if d.Binary || d.Large {
		image := func(s *string) string {
			if s == nil || len(*s) > maxDiffBytes {
				return ""
			}
			mime := http.DetectContentType([]byte((*s)[:min(len(*s), 512)]))
			switch mime {
			case "image/png", "image/jpeg", "image/webp", "image/gif", "image/bmp", "image/x-icon":
				return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString([]byte(*s))
			}
			return ""
		}
		d.OldImage, d.NewImage = image(before), image(after)
		none := ""
		if before != nil {
			d.Before = &none
		}
		if after != nil {
			d.After = &none
		}
	}
	return d
}

// branchBase is where the branch left the repository's main line, and
// that line's name: the remote's default branch, else main or master.
func branchBase(ctx context.Context, cwd string) (commit, name string) {
	refs := []string{"origin/main", "origin/master", "main", "master"}
	if def, err := gitExec(ctx, cwd, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); err == nil && def != "" {
		refs = append([]string{def}, refs...)
	}
	for _, ref := range refs {
		if _, err := gitExec(ctx, cwd, "rev-parse", "--verify", "-q", ref+"^{commit}"); err != nil {
			continue
		}
		if mb, err := gitExec(ctx, cwd, "merge-base", "HEAD", ref); err == nil && mb != "" {
			return mb, strings.TrimPrefix(ref, "origin/")
		}
	}
	return "", ""
}

// repoTop is the repository's top folder spelled as cwd is, so that paths
// under it match the session's, symbolic links and all.
func repoTop(ctx context.Context, cwd string) (string, error) {
	prefix, err := gitExec(ctx, cwd, "rev-parse", "--show-prefix")
	if err != nil {
		return "", err
	}
	top := filepath.Clean(cwd)
	if prefix != "" {
		for range strings.Split(strings.TrimSuffix(prefix, "/"), "/") {
			top = filepath.Dir(top)
		}
	}
	return top, nil
}

// workspaceDiff reads a file of the folder's repository as HEAD has it and
// as it is on disk; nil for a side that has no such file.
func workspaceDiff(ctx context.Context, q proto.WorkspaceQuery) (proto.ChangeDiff, error) {
	if !filepath.IsAbs(q.Cwd) || !filepath.IsAbs(q.Path) {
		return proto.ChangeDiff{}, proto.Errorf("bad_request", "cwd and path must be absolute")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	top, err := repoTop(ctx, q.Cwd)
	if err != nil {
		return proto.ChangeDiff{}, proto.Errorf("not_found", "not in a git repository")
	}
	rel, err := filepath.Rel(top, filepath.Clean(q.Path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return proto.ChangeDiff{}, proto.Errorf("bad_request", "%s is outside the repository", q.Path)
	}
	var before *string
	from := "HEAD"
	if q.Base {
		if from, _ = branchBase(ctx, q.Cwd); from == "" {
			return proto.ChangeDiff{}, proto.Errorf("not_found", "the branch has no base")
		}
	}
	if b, err := gitCommand(ctx, top, "show", from+":./"+filepath.ToSlash(rel)).Output(); err == nil {
		s := string(b)
		before = &s
	}
	fingerprint, after, err := reviewedFile(ctx, top, rel, true)
	if err != nil {
		return proto.ChangeDiff{}, err
	}
	d := TextDiff(q.Path, before, after)
	d.Fingerprint = fingerprint
	return d, nil
}

// commit preserves the legacy whole-folder action for callers without a selection.
func commit(ctx context.Context, p proto.Commit) (proto.Workspace, error) {
	if !filepath.IsAbs(p.Cwd) {
		return proto.Workspace{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	if strings.TrimSpace(p.Message) == "" {
		return proto.Workspace{}, proto.Errorf("bad_request", "empty commit message")
	}
	run, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dir := p.Cwd
	add := []string{"add", "-A"}
	args := []string{"commit", "-q", "-m", p.Message}
	if p.Paths != nil {
		if err := commitSelected(run, p); err != nil {
			return proto.Workspace{}, err
		}
		return workspace(ctx, p.Cwd)
	}
	if out, err := gitExec(run, dir, add...); err != nil {
		return proto.Workspace{}, proto.Errorf("internal", "git add: %s", out)
	}
	if out, err := gitExec(run, dir, args...); err != nil {
		return proto.Workspace{}, proto.Errorf("internal", "git commit: %s", out)
	}
	return workspace(ctx, p.Cwd)
}

func push(ctx context.Context, q proto.WorkspaceQuery) (proto.Workspace, error) {
	if !filepath.IsAbs(q.Cwd) {
		return proto.Workspace{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	run, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	if out, err := gitExec(run, q.Cwd, "push", "-u", "origin", "HEAD"); err != nil {
		return proto.Workspace{}, proto.Errorf("internal", "git push: %s", out)
	}
	return workspace(ctx, q.Cwd)
}

func createPR(ctx context.Context, p proto.CreatePR) (proto.Workspace, error) {
	if !filepath.IsAbs(p.Cwd) {
		return proto.Workspace{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	if strings.TrimSpace(p.Title) == "" {
		return proto.Workspace{}, proto.Errorf("bad_request", "PR title is required")
	}
	run, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	branch, err := gitExec(run, p.Cwd, "symbolic-ref", "--short", "HEAD")
	if err != nil || p.Branch != "" && branch != p.Branch {
		return proto.Workspace{}, proto.Errorf("conflict", "branch changed")
	}
	head, err := gitExec(run, p.Cwd, "rev-parse", "HEAD")
	if err != nil || p.Head != "" && p.Head != head {
		return proto.Workspace{}, proto.Errorf("conflict", "HEAD changed before creating PR")
	}
	if ghRun == nil {
		return proto.Workspace{}, proto.Errorf("internal", "gh is not available")
	}
	if out, err := gitExec(run, p.Cwd, "push", "-u", "origin", head+":refs/heads/"+branch); err != nil {
		return proto.Workspace{}, proto.Errorf("internal", "git push: %s", out)
	}
	if out, err := ghRun(run, p.Cwd, "pr", "create", "--title", p.Title, "--body", p.Body, "--head", branch); err != nil {
		return proto.Workspace{}, proto.Errorf("internal", "gh pr create: %s", strings.TrimSpace(string(out)))
	}
	// Read back the PR only as part of the explicit creation request.
	w, err := workspace(ctx, p.Cwd)
	if err == nil && w.Branch == branch && w.Head == head {
		w.PR, _ = readPR(run, p.Cwd, branch, w.Base)
	}
	return w, err
}

func checkout(ctx context.Context, p proto.Checkout) (proto.Workspace, error) {
	if !filepath.IsAbs(p.Cwd) {
		return proto.Workspace{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	br := strings.TrimSpace(p.Branch)
	if br == "" {
		return proto.Workspace{}, proto.Errorf("bad_request", "branch is required")
	}
	run, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if out, err := gitExec(run, p.Cwd, "checkout", br); err != nil {
		return proto.Workspace{}, proto.Errorf("internal", "git checkout: %s", out)
	}
	return workspace(ctx, p.Cwd)
}

// discard takes the files back to HEAD: tracked ones are restored, ones
// HEAD lacks are deleted. With no paths it takes every file not committed.
func discard(ctx context.Context, p proto.Discard) (proto.Workspace, error) {
	if !filepath.IsAbs(p.Cwd) {
		return proto.Workspace{}, proto.Errorf("bad_request", "cwd must be absolute")
	}
	paths := p.Paths
	if len(paths) == 0 {
		w, err := workspace(ctx, p.Cwd)
		if err != nil {
			return proto.Workspace{}, err
		}
		for _, f := range w.Files {
			paths = append(paths, f.Path)
		}
	}
	run, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	root, err := repoTop(run, p.Cwd)
	if err != nil {
		return proto.Workspace{}, err
	}
	if p.Head != "" {
		if head, err := gitExec(run, root, "rev-parse", "--verify", "HEAD"); err != nil || head != p.Head {
			return proto.Workspace{}, proto.Errorf("conflict", "HEAD changed")
		}
	}
	tree, err := os.OpenRoot(root)
	if err != nil {
		return proto.Workspace{}, err
	}
	defer tree.Close()
	// Validate the whole selection before restoring any file.
	var rels []string
	for _, path := range paths {
		if !filepath.IsAbs(path) {
			path = filepath.Join(p.Cwd, path)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." || strings.EqualFold(strings.SplitN(filepath.ToSlash(rel), "/", 2)[0], ".git") {
			return proto.Workspace{}, proto.Errorf("bad_request", "%s is outside the folder", path)
		}
		if info, err := tree.Lstat(rel); err != nil && !os.IsNotExist(err) {
			return proto.Workspace{}, err
		} else if err == nil && info.IsDir() {
			return proto.Workspace{}, proto.Errorf("bad_request", "directories cannot be discarded")
		}
		if err := checkReviewed(run, root, rel, p.Reviewed[path]); err != nil {
			return proto.Workspace{}, err
		}
		rels = append(rels, rel)
	}
	for _, rel := range rels {
		if _, err := gitExec(run, root, "cat-file", "-e", "HEAD:"+filepath.ToSlash(rel)); err == nil {
			if out, err := gitExec(run, root, "--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--worktree", "--", rel); err != nil {
				return proto.Workspace{}, proto.Errorf("internal", "git restore: %s", out)
			}
			continue
		}
		if out, err := gitExec(run, root, "--literal-pathspecs", "rm", "-q", "--cached", "--ignore-unmatch", "--", rel); err != nil {
			return proto.Workspace{}, proto.Errorf("conflict", "git rm: %s", out)
		}
		if err := tree.Remove(rel); err != nil && !os.IsNotExist(err) {
			return proto.Workspace{}, err
		}
	}
	return workspace(ctx, p.Cwd)
}

// Uncommitted 为提交说明收集变更。统计和新增文件名也计入总字节数，
// 文件多时仍给实际补丁预留空间，保留原来的 8 KB 补丁上限。
func Uncommitted(ctx context.Context, cwd string, limit int) string {
	if limit <= 0 {
		return ""
	}
	stat := gitOut(ctx, cwd, "diff", "HEAD", "--stat")
	if files := gitOut(ctx, cwd, "ls-files", "--others", "--exclude-standard"); files != "" {
		stat += "\nNew files:\n" + files
	}
	diff := gitOut(ctx, cwd, "diff", "HEAD")
	patch := clipChanges(diff, min(8000, limit-1))
	return clipChanges(stat, limit-len(patch)-1) + "\n" + patch
}

// 按字节截断时丢弃末尾残缺的 UTF-8 字符，省略标记也要算在内。
func clipChanges(text string, limit int) string {
	const suffix = "\n…"
	if len(text) <= limit {
		return text
	}
	if limit < len(suffix) {
		return ""
	}
	end := limit - len(suffix)
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + suffix
}
