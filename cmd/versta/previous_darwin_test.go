package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGoBackToTheVersionReplaced(t *testing.T) {
	dir, data := t.TempDir(), t.TempDir()
	app := filepath.Join(dir, "Versta.app")
	bundle := func(at, version string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(at, "Contents", "MacOS"), 0o755); err != nil {
			t.Fatal(err)
		}
		for name, text := range map[string]string{
			"Info.plist":   `<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleIdentifier</key><string>test.versta</string><key>CFBundleExecutable</key><string>Versta</string><key>CFBundleShortVersionString</key><string>` + version + `</string></dict></plist>`,
			"MacOS/Versta": "#!/bin/sh\n",
		} {
			if err := os.WriteFile(filepath.Join(at, "Contents", name), []byte(text), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if out, err := exec.Command("codesign", "-s", "-", at).CombinedOutput(); err != nil {
			t.Fatalf("%s", out)
		}
	}
	bundle(app, "0.3.7")
	if err := keepPrevious(app, data); err != nil || bundleVersion(previousApp(data)) != "" {
		t.Fatal("kept what there is not", err)
	}
	prev := filepath.Join(dir, ".Versta.app.previous")
	bundle(filepath.Join(prev, "Versta.app"), "0.3.6")
	if err := keepPrevious(app, data); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(prev); err != nil { // as the updater does
		t.Fatal(err)
	}
	kept := previousApp(data)
	if got := bundleVersion(kept); got != "0.3.6" {
		t.Fatal(got)
	}
	swap := func(now, other string) {
		t.Helper()
		running := exec.Command("sleep", "0.3")
		if err := running.Start(); err != nil {
			t.Fatal(err)
		}
		go running.Wait()
		cmd, err := swapHelper(running.Process.Pid, app, kept, "")
		if err != nil {
			t.Fatal(err)
		}
		if bundleVersion(app) == now {
			t.Error("swapped under the running app")
		}
		if err := cmd.Wait(); err != nil && bundleVersion(app) != now {
			t.Fatal(err)
		}
		if bundleVersion(app) != now || bundleVersion(kept) != other {
			t.Fatalf("%s, with %s kept", bundleVersion(app), bundleVersion(kept))
		}
	}
	swap("0.3.6", "0.3.7")
	swap("0.3.7", "0.3.6") // and forward again

	if err := os.WriteFile(filepath.Join(kept, "Contents", "MacOS", "Versta"), []byte("changed"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := swapHelper(os.Getpid(), app, kept, ""); err == nil {
		t.Error("took a version that was tampered with")
	}
}
