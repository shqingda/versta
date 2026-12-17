package host

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
	fp, dirty, err := repoSnapshot(ctx, dir)
	if err != nil {
		return RepoFingerprint{}, err
	}
	sum := sha256.Sum256([]byte(fp.Head + "\x00" + fp.IndexHash + "\x00" + fp.StatusHash))
	return RepoFingerprint{Name: name, Path: dir, Head: fp.Head, Dirty: dirty, ContentHash: hex.EncodeToString(sum[:])}, nil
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

var previewID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9-]{0,39}$`)

// Never merge the caller environment. Even PATH and runtime preload hooks
// can redirect an offline child to a login wrapper.
func BuildIsolatedPreviewConfig(baseDir, candidateID string, _ []string) (IsolatedPreviewConfig, error) {
	if !filepath.IsAbs(baseDir) || !previewID.MatchString(candidateID) {
		return IsolatedPreviewConfig{}, errors.New("invalid preview root or candidate ID")
	}
	root, err := os.MkdirTemp(baseDir, "p-")
	if err != nil {
		return IsolatedPreviewConfig{}, err
	}
	home := filepath.Join(root, "home")
	data := filepath.Join(root, ".versta-offline")
	cache := filepath.Join(root, "cache")
	config := filepath.Join(root, "config")
	tmp := filepath.Join(root, "tmp")
	for _, d := range []string{home, data, cache, config, tmp} {
		if err := os.Mkdir(d, 0700); err != nil {
			os.RemoveAll(root)
			return IsolatedPreviewConfig{}, err
		}
	}
	env := map[string]string{
		"HOME": home, "TMPDIR": tmp, "XDG_CACHE_HOME": cache, "XDG_CONFIG_HOME": config,
		"PATH": "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin", "LANG": "en_US.UTF-8",
		"VERSTA_PREVIEW_APP_ID": "com.versta.preview." + candidateID,
		"VERSTA_DEMO":           root, "VERSTA_DEMO_MODE": "offline", "OGMA_OFFLINE": "1",
	}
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
	ExpectedHash  string
	ActualHash    string
	RunningTasks  int
	TestsPassed   bool
	DBCompatible  bool
	BackupPath    string
	UserConfirmed bool
}

// ValidateSwitchPrecheck ensures fingerprint match, zero active tasks, passing
// tests, compatible DB, backup presence, and explicit user confirmation.
func ValidateSwitchPrecheck(c SwitchPrecheck) error {
	if err := ValidateRehearsal(c); err != nil {
		return err
	}
	if !c.UserConfirmed {
		return errors.New("official version switch requires explicit user confirmation")
	}
	return nil
}

// ValidateRehearsal checks technical prerequisites only. It never grants consent.
func ValidateRehearsal(c SwitchPrecheck) error {
	if c.ExpectedHash == "" || c.ExpectedHash != c.ActualHash {
		return errors.New("candidate content fingerprint mismatch")
	}
	if c.RunningTasks != 0 {
		return fmt.Errorf("cannot switch while %d task(s) are running", c.RunningTasks)
	}
	if !c.TestsPassed {
		return errors.New("candidate tests have not passed")
	}
	if !c.DBCompatible {
		return errors.New("database schema compatibility check failed")
	}
	info, err := os.Lstat(c.BackupPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("missing or invalid rollback backup")
	}
	return nil
}
