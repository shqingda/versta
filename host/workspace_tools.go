package host

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/shqingda/versta/host/skills"
	"github.com/shqingda/versta/proto"
)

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
	cmd.Env = append(cmd.Environ(), "GOPROXY=off", "GOTOOLCHAIN=local", "CARGO_NET_OFFLINE=true", "npm_config_offline=true", "npm_config_audit=false")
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
	if scope != "global" {
		return "", errors.New("invalid memory scope")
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
	b, err := skills.ReadMemory(filepath.Dir(filepath.Dir(p)))
	if os.IsNotExist(err) {
		return "", nil
	}
	return b, err
}

func WriteMemory(scope, cwd, content string) error {
	p, err := MemoryPath(scope, cwd)
	if err != nil {
		return err
	}
	return skills.WriteConfig(filepath.Dir(filepath.Dir(p)), "MEMORY.md", []byte(content))
}

// SaveProjectFormatters writes .versta/formatters.json for a project.
func SaveProjectFormatters(cwd string, rules []proto.FormatterInfo) error {
	if cwd == "" {
		return errors.New("missing project directory")
	}
	b, err := json.MarshalIndent(rules, "", "  ")
	if err != nil {
		return err
	}
	return skills.WriteConfig(cwd, "formatters.json", append(b, '\n'))
}
