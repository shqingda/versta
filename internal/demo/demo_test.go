package demo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigureExistingDemo(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "config.json")
	if err := os.WriteFile(path, []byte(`{"fallback":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	fixture, err := filepath.Abs("../../ogma/testdata/fixture.mjs")
	if err != nil {
		t.Fatal(err)
	}
	// 默认启动会反复打开同一个目录。
	for range 2 {
		if err := Configure(home, fixture); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Fallback []string
		Plugins  []struct {
			Path    string
			Trusted bool
		}
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Fallback == nil || len(cfg.Plugins) != 1 || cfg.Plugins[0].Path != fixture || !cfg.Plugins[0].Trusted {
		t.Fatalf("演示配置未正确合并: %s", data)
	}
}
