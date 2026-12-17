package host

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/proto"
)

// Build the commit in a throwaway index. The user's working files are never
// rewritten. Only selected, previously unstaged paths are synced on success.
func commitSelected(ctx context.Context, p proto.Commit) error {
	if len(p.Paths) == 0 {
		return proto.Errorf("bad_request", "no files selected")
	}
	dir, err := repoTop(ctx, p.Cwd)
	if err != nil {
		return err
	}
	head, headErr := gitExec(ctx, dir, "rev-parse", "--verify", "HEAD")
	if p.Head != "" && head != p.Head || mergeHead(ctx, dir) != "" {
		return proto.Errorf("conflict", "repository changed; review again")
	}
	paths := []string{}
	for _, path := range p.Paths {
		rel, err := filepath.Rel(dir, path)
		if err != nil || !filepath.IsLocal(rel) || rel == "." {
			return proto.Errorf("bad_request", "not a repository file")
		}
		if info, err := os.Lstat(path); err == nil && info.IsDir() {
			return proto.Errorf("bad_request", "directories cannot be selected")
		}
		if err := checkReviewed(ctx, dir, rel, p.Reviewed[path]); err != nil {
			return err
		}
		paths = append(paths, rel)
	}
	clean := func() bool {
		args := []string{"--literal-pathspecs", "diff", "--cached", "--quiet"}
		if headErr == nil {
			args = append(args, head)
		}
		_, err := gitExec(ctx, dir, append(append(args, "--"), paths...)...)
		return err == nil
	}
	if !clean() {
		return proto.Errorf("conflict", "selection contains staged changes")
	}
	tmp, err := os.MkdirTemp("", "versta-index-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	index := func(input string, args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "--literal-pathspecs"}, args...)...)
		cmd.Env = append(cmd.Environ(), "GIT_INDEX_FILE="+filepath.Join(tmp, "index"))
		cmd.Stdin = strings.NewReader(input)
		b, err := cmd.CombinedOutput()
		if err != nil {
			return "", proto.Errorf("internal", "git %s: %s", args[0], b)
		}
		return strings.TrimSpace(string(b)), nil
	}
	base := head
	if headErr != nil {
		base = "--empty"
	}
	if _, err = index("", "read-tree", base); err != nil {
		return err
	}
	if _, err = index("", append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return err
	}
	for i, path := range p.Paths {
		part, ok := p.Partial[path]
		if !ok {
			continue
		}
		d, err := workspaceDiff(ctx, proto.WorkspaceQuery{Cwd: dir, Path: path})
		if err != nil || d.Before == nil || d.After == nil || *d.Before != part.Before || *d.After != part.After {
			return proto.Errorf("conflict", "%s changed; review again", paths[i])
		}
		entry, err := index("", "ls-files", "-s", "--", paths[i])
		if err != nil || !strings.HasPrefix(entry, "100") {
			return proto.Errorf("conflict", "expected regular file")
		}
		oid, err := index(part.Text, "hash-object", "-w", "--path="+paths[i], "--stdin")
		if err != nil {
			return err
		}
		if _, err = index("", "update-index", "--cacheinfo", strings.Fields(entry)[0], oid, paths[i]); err != nil {
			return err
		}
	}
	if _, err = index("", "commit", "-q", "-m", p.Message); err != nil {
		return err
	}
	if headErr == nil && !clean() {
		return proto.Errorf("conflict", "commit created; index changed, review staging")
	}
	if out, err := gitExec(ctx, dir, append([]string{"--literal-pathspecs", "reset", "-q", "HEAD", "--"}, paths...)...); err != nil {
		return proto.Errorf("internal", "commit created; git reset: %s", out)
	}
	return nil
}
