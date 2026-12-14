package host

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// EngineConfigPreview describes a pending user-level config edit for an
// external engine (Codex, Grok Build, Pi, OpenCode) with version-checked write.
type EngineConfigPreview struct {
	Engine       string `json:"engine"`
	Path         string `json:"path"`
	ExpectedHash string `json:"expectedHash"`
	Before       string `json:"before"`
	After        string `json:"after"`
}

func configHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// PreviewEngineConfigWrite reads the current user-level config file and
// prepares a version-checked preview without writing to disk.
func PreviewEngineConfigWrite(engine, path, proposed string) (EngineConfigPreview, error) {
	if engine == "" || path == "" {
		return EngineConfigPreview{}, errors.New("missing engine or config path")
	}
	before, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return EngineConfigPreview{}, err
	}
	return EngineConfigPreview{
		Engine:       engine,
		Path:         path,
		ExpectedHash: configHash(before),
		Before:       string(before),
		After:        proposed,
	}, nil
}

// ApplyEngineConfigWrite atomically writes proposed content to path only if
// the file on disk still matches expectedHash (preventing silent clobber).
func ApplyEngineConfigWrite(path, expectedHash, proposed string) error {
	if path == "" {
		return errors.New("empty config path")
	}
	cur, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if expectedHash != "" && configHash(cur) != expectedHash {
		return fmt.Errorf("config file changed on disk since preview; reload before saving")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".versta-cfg-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.WriteString(proposed); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
