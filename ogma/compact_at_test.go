package ogma

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompactAtIsTheAgentsOwn(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GROK_HOME", home)
	if got := compactAt("grok", 1000); got != 850 {
		t.Errorf("Grok's default: %d", got)
	}
	if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("[session]\nauto_compact_threshold_percent = 70 # early\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := compactAt("grok", 1000); got != 700 {
		t.Errorf("as set in Grok: %d", got)
	}
	if got := compactAt("acp:lab", 1000); got != 0 {
		t.Errorf("made up for an unknown agent: %d", got)
	}
}
