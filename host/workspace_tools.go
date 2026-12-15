package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/proto"
)

// ProjectWorktree describes one Git worktree belonging to a repository.
type ProjectWorktree struct {
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	Head   string `json:"head,omitempty"`
	Main   bool   `json:"main,omitempty"`
	Dirty  bool   `json:"dirty,omitempty"`
	Ahead  bool   `json:"ahead,omitempty"`
	Kept   bool   `json:"kept,omitempty"`
}

// CommitFingerprint verifies target HEAD, staged index, and working-tree state
// between preview and commit/merge execution.
type CommitFingerprint struct {
	Head       string `json:"head"`
	IndexHash  string `json:"indexHash"`
	StatusHash string `json:"statusHash"`
}

// LSPServer describes an auto-discovered language server on PATH.
type LSPServer struct {
	Name       string   `json:"name"`
	Binary     string   `json:"binary"`
	Path       string   `json:"path"`
	Extensions []string `json:"extensions"`
}

// DiagnosticResult holds standalone diagnostic command output for a project.
type DiagnosticResult struct {
	Tool    string `json:"tool"`
	Success bool   `json:"success"`
	Output  string `json:"output"`
}

func canonicalPath(p string) string {
	c := filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(c); err == nil {
		return r
	}
	return c
}

func worktreeKeptKey(path string) string { return "worktree-kept:" + canonicalPath(path) }

func (h *Host) SetWorktreeKept(ctx context.Context, path string, kept bool) error {
	if h.Store == nil || path == "" {
		return errors.New("missing store or worktree path")
	}
	if !kept {
		return h.Store.DeleteSetting(ctx, worktreeKeptKey(path))
	}
	return h.Store.SetSetting(ctx, worktreeKeptKey(path), []byte("1"))
}

func (h *Host) isWorktreeKept(ctx context.Context, path string) bool {
	if h.Store == nil {
		return false
	}
	v, err := h.Store.Setting(ctx, worktreeKeptKey(path))
	return err == nil && len(v) > 0
}

// ListProjectWorktrees lists all Git worktrees of repoDir with dirty/ahead/kept status.
func (h *Host) ListProjectWorktrees(ctx context.Context, repoDir string) ([]ProjectWorktree, error) {
	top, err := repoTop(ctx, repoDir)
	if err != nil {
		return nil, err
	}
	out, err := gitExec(ctx, top, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}
	var list []ProjectWorktree
	var cur *ProjectWorktree
	flush := func() {
		if cur == nil || cur.Path == "" {
			return
		}
		if len(list) == 0 {
			cur.Main = true
		}
		if st, err := gitExec(ctx, cur.Path, "status", "--porcelain"); err == nil && strings.TrimSpace(st) != "" {
			cur.Dirty = true
		}
		if cur.Branch != "" && !cur.Main {
			if cnt, err := gitExec(ctx, top, "rev-list", "--count", "HEAD.."+cur.Branch); err == nil && strings.TrimSpace(cnt) != "0" && strings.TrimSpace(cnt) != "" {
				cur.Ahead = true
			}
		}
		cur.Kept = h.isWorktreeKept(ctx, cur.Path)
		list = append(list, *cur)
		cur = nil
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			flush()
			continue
		}
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			flush()
			cur = &ProjectWorktree{Path: p}
		} else if cur != nil {
			if hsh, ok := strings.CutPrefix(line, "HEAD "); ok {
				cur.Head = hsh
			} else if br, ok := strings.CutPrefix(line, "branch refs/heads/"); ok {
				cur.Branch = br
			}
		}
	}
	flush()
	return list, nil
}

// CleanProjectWorktree removes a non-main worktree only when it is not kept,
// dirty, or ahead of HEAD.
func (h *Host) CleanProjectWorktree(ctx context.Context, repoDir, path string) error {
	list, err := h.ListProjectWorktrees(ctx, repoDir)
	if err != nil {
		return err
	}
	cleanTarget := canonicalPath(path)
	for _, wt := range list {
		if canonicalPath(wt.Path) != cleanTarget {
			continue
		}
		if wt.Main {
			return errors.New("cannot remove main repository worktree")
		}
		if wt.Kept {
			return errors.New("worktree is marked kept; unmark before cleaning")
		}
		if wt.Dirty || wt.Ahead {
			return errors.New("worktree has uncommitted or unmerged work")
		}
		top, err := repoTop(ctx, repoDir)
		if err != nil {
			return err
		}
		if out, err := gitExec(ctx, top, "worktree", "remove", wt.Path); err != nil {
			return fmt.Errorf("worktree remove: %s (%w)", out, err)
		}
		return nil
	}
	return errors.New("worktree not found")
}

// GitStage stages specific relative paths in repoDir.
func GitStage(ctx context.Context, repoDir string, relPaths []string) error {
	if len(relPaths) == 0 {
		return errors.New("no paths to stage")
	}
	top, err := repoTop(ctx, repoDir)
	if err != nil {
		return err
	}
	args := append([]string{"add", "--"}, relPaths...)
	_, err = gitExec(ctx, top, args...)
	return err
}

// GitUnstage unstages specific relative paths in repoDir.
func GitUnstage(ctx context.Context, repoDir string, relPaths []string) error {
	if len(relPaths) == 0 {
		return errors.New("no paths to unstage")
	}
	top, err := repoTop(ctx, repoDir)
	if err != nil {
		return err
	}
	args := append([]string{"reset", "HEAD", "--"}, relPaths...)
	_, err = gitExec(ctx, top, args...)
	return err
}

// CommitPreviewFingerprint captures HEAD, staged index diff hash, and full
// status hash so commit/merge execution can verify nothing drifted since preview.
func CommitPreviewFingerprint(ctx context.Context, repoDir string) (CommitFingerprint, error) {
	top, err := repoTop(ctx, repoDir)
	if err != nil {
		return CommitFingerprint{}, err
	}
	head, _ := gitExec(ctx, top, "rev-parse", "--verify", "HEAD")
	idxDiff, _ := gitExec(ctx, top, "diff", "--cached", "--raw")
	st, _ := gitExec(ctx, top, "status", "--porcelain")
	hash := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:8])
	}
	return CommitFingerprint{
		Head:       strings.TrimSpace(head),
		IndexHash:  hash(idxDiff),
		StatusHash: hash(st),
	}, nil
}

// DiscoverLSPServers checks PATH for common language servers.
func DiscoverLSPServers() []LSPServer {
	candidates := []LSPServer{
		{Name: "Go (gopls)", Binary: "gopls", Extensions: []string{".go"}},
		{Name: "TypeScript", Binary: "typescript-language-server", Extensions: []string{".ts", ".tsx", ".js", ".jsx"}},
		{Name: "Rust", Binary: "rust-analyzer", Extensions: []string{".rs"}},
		{Name: "Python (pyright)", Binary: "pyright-langserver", Extensions: []string{".py"}},
		{Name: "C/C++ (clangd)", Binary: "clangd", Extensions: []string{".c", ".cc", ".cpp", ".h"}},
	}
	var out []LSPServer
	for _, c := range candidates {
		if p, err := exec.LookPath(c.Binary); err == nil {
			c.Path = p
			out = append(out, c)
		}
	}
	return out
}

// RunDiagnostics runs a read-only static diagnostic command appropriate for cwd.
func RunDiagnostics(ctx context.Context, cwd string) DiagnosticResult {
	var tool string
	var args []string
	switch {
	case regularFileExists(filepath.Join(cwd, "go.mod")):
		tool, args = "go", []string{"vet", "./..."}
	case regularFileExists(filepath.Join(cwd, "tsconfig.json")):
		tool, args = "npx", []string{"--no-install", "tsc", "--noEmit"}
	case regularFileExists(filepath.Join(cwd, "Cargo.toml")):
		tool, args = "cargo", []string{"check", "--message-format=short"}
	default:
		return DiagnosticResult{Tool: "none", Success: true, Output: "No supported diagnostic tool detected for this project."}
	}
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Dir = cwd
	out, err := cmd.CombinedOutput()
	return DiagnosticResult{
		Tool:    tool + " " + strings.Join(args, " "),
		Success: err == nil,
		Output:  RedactSecrets(strings.TrimSpace(string(out))),
	}
}

func regularFileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// MemoryPath returns the long-term memory file path for scope ("project" or "global").
func MemoryPath(scope, cwd string) (string, error) {
	if scope == "project" {
		if cwd == "" {
			return "", errors.New("missing project directory")
		}
		return filepath.Join(cwd, ".versta", "MEMORY.md"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".versta", "MEMORY.md"), nil
}

func ReadMemory(scope, cwd string) (string, error) {
	p, err := MemoryPath(scope, cwd)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return "", nil
	}
	return string(b), err
}

func WriteMemory(scope, cwd, content string) error {
	p, err := MemoryPath(scope, cwd)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(content), 0o600)
}

// SaveProjectFormatters writes .versta/formatters.json for a project.
func SaveProjectFormatters(cwd string, rules []proto.FormatterInfo) error {
	if cwd == "" {
		return errors.New("missing project directory")
	}
	dir := filepath.Join(cwd, ".versta")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "formatters.json"), append(b, '\n'), 0o600)
}
