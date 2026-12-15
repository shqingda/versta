package view

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

// RegistryAgent is one agent of the official ACP registry. Kind says how it
// is distributed ("npx", "uvx" or "binary"); Command is what adding it runs.
// Browsing never runs or installs anything: only the user's "Use" adds an
// agent, after a confirmation that shows Command.
type RegistryAgent struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Repository  string   `json:"repository"`
	Website     string   `json:"website,omitempty"`
	Authors     []string `json:"authors,omitempty"`
	License     string   `json:"license,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	Command     []string `json:"command,omitempty"`
	// Installed is a binary agent whose command is already on PATH, or an
	// npx/uvx agent whose runner is.
	Installed bool `json:"installed,omitempty"`
	Added     bool `json:"added,omitempty"`
	env       []string
}

type registryDist struct {
	Package string            `json:"package"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	Cmd     string            `json:"cmd"`
}

// ACPRegistry is only called by the explicit online directory action.
func (v *Versta) ACPRegistry(ctx context.Context) ([]RegistryAgent, error) {
	if os.Getenv("OGMA_OFFLINE") == "1" || os.Getenv("VERSTA_DEMO") != "" && os.Getenv("VERSTA_DEMO_MODE") != "real" {
		return nil, errors.New("Offline demo")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://cdn.agentclientprotocol.com/registry/v1/latest/registry.json", nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ACP registry: %s", resp.Status)
	}
	agents, err := readRegistry(resp.Body)
	if err != nil {
		return nil, err
	}
	v.s.call(func() {
		v.s.registry = map[string]RegistryAgent{}
		for i, a := range agents {
			v.s.registry[a.ID] = a
			if set := v.s.c.Settings; set != nil {
				agents[i].Added = slices.ContainsFunc(set.External, func(e proto.ExternalAgent) bool { return e.Registry == a.ID })
			}
		}
	})
	return agents, nil
}

// UseRegistryAgent adds an agent from the last directory listing as a custom
// ACP agent, turned on. npx and uvx agents are fetched by their runner the
// first time they start.
func (v *Versta) UseRegistryAgent(id string) error {
	var a RegistryAgent
	var ok bool
	v.s.call(func() { a, ok = v.s.registry[id] })
	if !ok || len(a.Command) == 0 {
		return errNoRequest
	}
	path, err := exec.LookPath(a.Command[0])
	if err != nil {
		return fmt.Errorf("%s: %w", a.Command[0], err)
	}
	return v.SaveAgent(AgentForm{Name: a.Name, Path: path, Args: a.Command[1:], Env: a.env, Enabled: true, Registry: a.ID})
}

func readRegistry(r io.Reader) ([]RegistryAgent, error) {
	var catalog struct {
		Agents []struct {
			RegistryAgent
			Distribution map[string]json.RawMessage `json:"distribution"`
		} `json:"agents"`
	}
	const maxBytes = 4 << 20
	raw, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxBytes || json.Unmarshal(raw, &catalog) != nil || catalog.Agents == nil {
		return nil, errors.New("invalid ACP registry")
	}
	out := []RegistryAgent{}
	seen := map[string]bool{}
	for _, raw := range catalog.Agents {
		a := raw.RegistryAgent
		if a.ID == "" || a.Name == "" || seen[a.ID] {
			continue
		}
		a.Kind, a.Command, a.env, a.Installed = registryCommand(raw.Distribution)
		seen[a.ID] = true
		a.Repository = httpsURL(a.Repository)
		a.Website = httpsURL(a.Website)
		out = append(out, a)
	}
	return out, nil
}

var pkgRe = regexp.MustCompile(`^(@[a-z0-9][\w.-]*/)?[a-zA-Z0-9][\w.-]*(@[\w.+-]+)?$`)

// registryCommand is how the agent runs on this Mac: npx or uvx with its
// package, or a binary already on PATH. Binaries are not downloaded.
func registryCommand(dist map[string]json.RawMessage) (kind string, cmd, env []string, installed bool) {
	for _, k := range []string{"npx", "uvx"} {
		var d registryDist
		if json.Unmarshal(dist[k], &d) != nil || !pkgRe.MatchString(d.Package) {
			continue
		}
		cmd = []string{k}
		if k == "npx" {
			cmd = append(cmd, "-y")
		}
		cmd = append(cmd, d.Package)
		cmd = append(cmd, d.Args...)
		for key, val := range d.Env {
			env = append(env, key+"="+val)
		}
		slices.Sort(env)
		_, err := exec.LookPath(k)
		return k, cmd, env, err == nil
	}
	if bins, ok := dist["binary"]; ok {
		var per map[string]registryDist
		_ = json.Unmarshal(bins, &per)
		arch := map[string]string{"arm64": "aarch64", "amd64": "x86_64"}[runtime.GOARCH]
		d := per["darwin-"+arch]
		name := filepath.Base(strings.TrimSpace(d.Cmd))
		if name == "" || name == "." || name == "/" {
			return "binary", nil, nil, false
		}
		if p, err := exec.LookPath(name); err == nil {
			return "binary", append([]string{p}, d.Args...), nil, true
		}
		return "binary", nil, nil, false
	}
	return "", nil, nil, false
}

// httpsURL keeps only plain https links from the directory.
func httpsURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" {
		return ""
	}
	return raw
}
