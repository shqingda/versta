package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// RepoFingerprint binds a candidate build to the exact HEAD commit AND working
// tree / index content (not just HEAD), preventing stale or unverified switches.
type RepoFingerprint struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Head        string `json:"head"`
	Dirty       bool   `json:"dirty"`
	ContentHash string `json:"contentHash"`
}

// ComputeRepoFingerprint computes HEAD + working/staged diff SHA-256 for dir.
func ComputeRepoFingerprint(ctx context.Context, name, dir string) (RepoFingerprint, error) {
	if strings.TrimSpace(dir) == "" {
		return RepoFingerprint{}, errors.New("empty repo path")
	}
	runGit := func(args ...string) (string, error) {
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		out, err := cmd.Output()
		if err != nil {
			return "", err
		}
		return string(out), nil
	}
	head, err := runGit("rev-parse", "HEAD")
	if err != nil {
		return RepoFingerprint{}, fmt.Errorf("git rev-parse HEAD in %s: %w", dir, err)
	}
	status, err := runGit("status", "--porcelain")
	if err != nil {
		return RepoFingerprint{}, err
	}
	diff, _ := runGit("diff", "HEAD")

	h := sha256.New()
	h.Write([]byte(strings.TrimSpace(head)))
	h.Write([]byte("\n---\n"))
	h.Write([]byte(status))
	h.Write([]byte("\n---\n"))
	h.Write([]byte(diff))

	return RepoFingerprint{
		Name:        name,
		Path:        dir,
		Head:        strings.TrimSpace(head),
		Dirty:       strings.TrimSpace(status) != "",
		ContentHash: hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// IsolatedPreviewConfig describes an isolated self-iteration preview instance
// that shares ZERO credentials, DB, Unix socket, cache, or update keys with the
// user's active Versta desktop client.
type IsolatedPreviewConfig struct {
	AppID      string            `json:"appId"`
	RootDir    string            `json:"rootDir"`
	HomeDir    string            `json:"homeDir"`
	DataDir    string            `json:"dataDir"`
	DBPath     string            `json:"dbPath"`
	SocketPath string            `json:"socketPath"`
	CacheDir   string            `json:"cacheDir"`
	Env        map[string]string `json:"env"`
}

var strippedPreviewEnvPrefixes = []string{
	"ANTHROPIC_", "OPENAI_", "GEMINI_", "GOOGLE_API_", "XAI_", "CLAUDE_", "AGY_",
	"VERSTA_UPDATE_KEY", "VERSTA_SIGNING_",
}

// BuildIsolatedPreviewConfig creates isolated directories under baseDir and
// constructs a sanitized environment without inheriting credentials or update keys.
func BuildIsolatedPreviewConfig(baseDir, candidateID string, baseEnv []string) (IsolatedPreviewConfig, error) {
	if strings.TrimSpace(candidateID) == "" {
		return IsolatedPreviewConfig{}, errors.New("empty candidate ID")
	}
	root := filepath.Join(baseDir, "preview-"+candidateID)
	home := filepath.Join(root, "home")
	data := filepath.Join(root, "data")
	cache := filepath.Join(root, "cache")
	for _, d := range []string{home, data, cache} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return IsolatedPreviewConfig{}, err
		}
	}
	env := make(map[string]string)
	for _, kv := range baseEnv {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		upper := strings.ToUpper(k)
		blocked := slices.ContainsFunc(strippedPreviewEnvPrefixes, func(p string) bool {
			return strings.HasPrefix(upper, p)
		})
		if blocked {
			continue
		}
		env[k] = v
	}
	env["HOME"] = home
	env["XDG_CACHE_HOME"] = cache
	env["VERSTA_PREVIEW_APP_ID"] = "com.versta.preview." + candidateID
	env["VERSTA_DATA_DIR"] = data

	return IsolatedPreviewConfig{
		AppID:      "com.versta.preview." + candidateID,
		RootDir:    root,
		HomeDir:    home,
		DataDir:    data,
		DBPath:     filepath.Join(data, "versta.db"),
		SocketPath: filepath.Join(data, "daemon.sock"),
		CacheDir:   cache,
		Env:        env,
	}, nil
}

// SwitchPrecheck verifies safety gates before switching to a newly built version.
type SwitchPrecheck struct {
	ExpectedHash   string
	ActualHash     string
	RunningTasks   int
	TestsPassed    bool
	DBCompatible   bool
	BackupPath     string
	UserConfirmed  bool
}

// ValidateSwitchPrecheck ensures fingerprint match, zero active tasks, passing
// tests, compatible DB, backup presence, and explicit user confirmation.
func ValidateSwitchPrecheck(c SwitchPrecheck) error {
	if c.ExpectedHash == "" || c.ExpectedHash != c.ActualHash {
		return errors.New("candidate content fingerprint mismatch")
	}
	if c.RunningTasks > 0 {
		return fmt.Errorf("cannot switch while %d task(s) are running", c.RunningTasks)
	}
	if !c.TestsPassed {
		return errors.New("candidate tests have not passed")
	}
	if !c.DBCompatible {
		return errors.New("database schema compatibility check failed")
	}
	if strings.TrimSpace(c.BackupPath) == "" {
		return errors.New("missing backup path for rollback")
	}
	if !c.UserConfirmed {
		return errors.New("official version switch requires explicit user confirmation")
	}
	return nil
}
