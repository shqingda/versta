package view

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// AgentCheck is what testing an agent's connection found.
type AgentCheck struct {
	Name     string `json:"name,omitempty"`
	Version  string `json:"version,omitempty"`
	Protocol int    `json:"protocol"`
}

// TestAgent runs the ACP initialize handshake once with the form's command,
// arguments and environment, then stops the process. Only the user's click
// calls it; nothing is sent beyond `initialize`.
func (v *Versta) TestAgent(ctx context.Context, f AgentForm) (AgentCheck, error) {
	if err := f.clean(); err != nil {
		return AgentCheck{}, err
	}
	if offlineDemoMode() {
		return AgentCheck{}, errors.New("Offline demo")
	}
	path := f.Path
	if path == "" && f.ID != "" {
		if b, ok := proto.Builtin(f.ID); ok {
			path = b.Binary
		}
	}
	if path == "" {
		return AgentCheck{}, errors.New(locales.AgentNeedsNameAndPath())
	}
	bin, err := exec.LookPath(path)
	if err != nil {
		return AgentCheck{}, fmt.Errorf("%s: %w", path, err)
	}
	args := f.Args
	if len(args) == 0 && f.ID != "" {
		if b, ok := proto.Builtin(f.ID); ok {
			args = b.Args
		}
	}
	return acpHandshake(ctx, bin, args, f.Env)
}

func offlineDemoMode() bool {
	return os.Getenv("OGMA_OFFLINE") == "1" || os.Getenv("VERSTA_DEMO") != "" && os.Getenv("VERSTA_DEMO_MODE") != "real"
}

func acpHandshake(ctx context.Context, bin string, args, env []string) (AgentCheck, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	in, err := cmd.StdinPipe()
	if err != nil {
		return AgentCheck{}, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return AgentCheck{}, err
	}
	stderr := &capped{n: 2048}
	cmd.Stderr = stderr
	cmd.WaitDelay = time.Second // a child of the agent may hold stderr open
	if err := cmd.Start(); err != nil {
		return AgentCheck{}, err
	}
	defer func() {
		_ = in.Close()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Wait()
	}()
	req := map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{
		"protocolVersion":    2,
		"clientInfo":         map[string]any{"name": "versta", "version": "1"},
		"clientCapabilities": map[string]any{},
	}}
	// An agent that failed at once no longer reads: its stderr, below, says
	// why, and a broken pipe would not.
	_ = json.NewEncoder(in).Encode(req)
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64*1024), 4<<20)
	for sc.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Result *struct {
				ProtocolVersion int `json:"protocolVersion"`
				AgentInfo       *struct {
					Name    string `json:"name"`
					Title   string `json:"title"`
					Version string `json:"version"`
				} `json:"agentInfo"`
			} `json:"result"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil || strings.TrimSpace(string(m.ID)) != "1" {
			continue
		}
		if m.Error != nil {
			return AgentCheck{}, errors.New(m.Error.Message)
		}
		if m.Result == nil || (m.Result.ProtocolVersion != 1 && m.Result.ProtocolVersion != 2) {
			return AgentCheck{}, errors.New(locales.AgentNotACP())
		}
		c := AgentCheck{Protocol: m.Result.ProtocolVersion}
		if i := m.Result.AgentInfo; i != nil {
			c.Name, c.Version = or(i.Title, i.Name), i.Version
		}
		return c, nil
	}
	if ctx.Err() != nil {
		return AgentCheck{}, errors.New(locales.AgentNoAnswer())
	}
	// stdout can close before all of stderr has arrived: Wait returns once it
	// has. An agent still running after a moment is stopped.
	_ = in.Close()
	stop := time.AfterFunc(2*time.Second, cancel)
	_ = cmd.Wait()
	stop.Stop()
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return AgentCheck{}, errors.New(msg)
	}
	return AgentCheck{}, errors.New(locales.AgentNotACP())
}

// capped keeps the first n bytes a process writes; safe to read while the
// process is still writing.
type capped struct {
	mu sync.Mutex
	b  strings.Builder
	n  int
}

func (w *capped) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if left := w.n - w.b.Len(); left > 0 {
		w.b.Write(p[:min(len(p), left)])
	}
	return len(p), nil
}

func (w *capped) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

var versionRe = regexp.MustCompile(`\d+\.\d+(?:\.\d+)?(?:[-+][0-9A-Za-z.-]+)?`)

// AgentVersion runs `<agent> --version` when the user asks. Protected agents
// (Claude Code, Antigravity) are never run for this.
func (v *Versta) AgentVersion(ctx context.Context, id string) error {
	if offlineDemoMode() {
		return errors.New("Offline demo")
	}
	var bin string
	v.s.call(func() { bin = versionablePath(v.s.engineRows, id) })
	if bin == "" {
		return errNoRequest
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return err
	}
	version := versionRe.FindString(string(out))
	if version == "" {
		return errors.New(locales.AgentNoVersion())
	}
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.engineVersions == nil {
			v.s.engineVersions = map[string]string{}
		}
		v.s.engineVersions[id] = version
		v.s.scanEngines()
		return nil, nil
	})
}

// RevealAgent shows an agent's executable in Finder.
func (v *Versta) RevealAgent(id string) error {
	var path string
	v.s.call(func() {
		for _, r := range v.s.engineRows {
			if r.ID == id && r.Found {
				path = r.Path
			}
		}
	})
	if path == "" || !filepath.IsAbs(path) {
		return errNoRequest
	}
	return exec.Command("open", "-R", path).Start()
}

// versionablePath is the executable `--version` may run for agent id, or ""
// for protected agents (also by symlink target), custom or missing ones.
func versionablePath(rows []EngineRow, id string) string {
	for _, r := range rows {
		if r.ID != id || !r.Found || r.Protected || r.Custom || isProtectedCLI(id, r.Path) {
			continue
		}
		if target, err := filepath.EvalSymlinks(r.Path); err != nil || isProtectedCLI(id, target) {
			return ""
		}
		return r.Path
	}
	return ""
}
