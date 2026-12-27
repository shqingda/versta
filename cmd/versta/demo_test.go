package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDemoModesKeepIndependentStores(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("VERSTA_OGMA_CMD", "/usr/bin/false")
	t.Setenv("VERSTA_DEMO_FIXTURE", filepath.Join(root, "fixture.mjs"))
	if err := os.WriteFile(os.Getenv("VERSTA_DEMO_FIXTURE"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(root, ".versta-data")
	offline := filepath.Join(root, ".versta-offline")
	if err := os.MkdirAll(filepath.Join(real, "ogma"), 0700); err != nil {
		t.Fatal(err)
	}
	original := map[string]string{
		"ogma/credentials.json": `{"mock":{}}`,
		"ogma/config.json":      `{"plugins":[],"keep":true}`,
		"daemon-mode.json":      `{"enabled":true}`,
		"terminal-tabs.json":    `{"mock":{}}`,
	}
	for name, data := range original {
		if err := os.WriteFile(filepath.Join(real, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// Open both databases at once, then return to real with no fixture.
	// Never start a desktop, a daemon, or a provider process.
	for _, mode := range []string{"", "offline", "invalid", "real"} {
		t.Setenv("VERSTA_DEMO_MODE", mode)
		want := offline
		if mode == "real" {
			want = real
			t.Setenv("VERSTA_DEMO_FIXTURE", "")
		}
		if dataDir(root) != want || daemonSocketPath(root) != filepath.Join(want, "daemon.sock") || readDaemonModePref(root).Enabled != (mode == "real") {
			t.Fatalf("mode %q selected the wrong store", mode)
		}
		if dataDir("") != verstaDir() || offlineDemo("") {
			t.Fatal("demo mode leaked into regular app")
		}
		if mode != "offline" && mode != "real" {
			continue
		}
		_, closeKernel, err := startOgma(root)
		if err != nil {
			t.Fatal(err)
		}
		defer closeKernel()
		if _, err := os.Stat(filepath.Join(want, "versta.db")); err != nil {
			t.Fatal(err)
		}
	}
	for name, data := range original {
		if b, err := os.ReadFile(filepath.Join(real, name)); err != nil || string(b) != data {
			t.Fatalf("changed %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(offline, "ogma", "credentials.json")); !os.IsNotExist(err) {
		t.Fatal("sign-ins leaked into offline store")
	}
}

func TestDemoLauncher(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	for name, script := range map[string]string{
		"bun": "mkdir -p web/dist", // what the build leaves
		"go":  `printf 'selected=%s|%s|%s|%s\n' "$VERSTA_DEMO_MODE" "$VERSTA_DEMO" "${VERSTA_DEMO_FIXTURE:+fixture}" "$*"`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Join(dir, "versta-demo")
	for _, tc := range []struct{ args, mode, fixture, launch string }{
		{"", "offline", "fixture", "run ./cmd/versta"},
		{"--real", "real", "", "run ./cmd/versta"},
		{"--real --dev", "real", "", "tool mygo dev -sign -"},
		{"--offline --adhoc", "offline", "fixture", "tool mygo dev -sign -"},
		{"--offline --real", "", "", ""},
	} {
		cmd := exec.Command("../../scripts/demo.sh", strings.Fields(tc.args)...)
		cmd.Env = []string{"HOME=" + dir, "TMPDIR=" + dir, "PATH=" + bin + ":/usr/bin:/bin", "GIT_CONFIG_NOSYSTEM=1", "VERSTA_DEMO_MODE=real", "VERSTA_DEMO_FIXTURE=stale", "VERSTA_OGMA_CMD=/usr/bin/false"}
		out, err := cmd.CombinedOutput()
		if tc.mode == "" {
			if err == nil || strings.Contains(string(out), "selected=") {
				t.Fatalf("ambiguous launch: %s", out)
			}
			continue
		}
		want := "selected=" + strings.Join([]string{tc.mode, root, tc.fixture, tc.launch}, "|")
		if err != nil || !strings.Contains(string(out), want) {
			t.Fatalf("%s: %v, want %q in %s", tc.args, err, want, out)
		}
	}
}
