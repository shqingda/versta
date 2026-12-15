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
	"time"
)

// RegistryAgent deliberately excludes install commands, environment variables
// and remote images. Browsing metadata must never launch or install a CLI.
type RegistryAgent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Repository  string `json:"repository"`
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
	return readRegistry(resp.Body)
}

func readRegistry(r io.Reader) ([]RegistryAgent, error) {
	var catalog struct {
		Agents []RegistryAgent `json:"agents"`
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
	for _, a := range catalog.Agents {
		if a.ID == "" || a.Name == "" || seen[a.ID] {
			continue
		}
		seen[a.ID] = true
		u, err := url.Parse(a.Repository)
		if err != nil || u.Scheme != "https" || u.User != nil || u.Host == "" {
			a.Repository = ""
		}
		out = append(out, a)
	}
	return out, nil
}
