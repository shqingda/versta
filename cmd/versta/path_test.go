package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShellPath(t *testing.T) {
	sh := filepath.Join(t.TempDir(), "sh")
	// Start files that print, and set a PATH of their own.
	script := "#!/bin/sh\necho PATH=/wrong\nPATH=/opt/mine/bin:/usr/bin:/bin\nexport PATH\neval \"$2\"\n"
	if err := os.WriteFile(sh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := shellPath(sh); got != "/opt/mine/bin:/usr/bin:/bin" {
		t.Errorf("shell path %q", got)
	}
	if got := shellPath("/nonexistent"); got != "" {
		t.Errorf("no shell gave %q", got)
	}
	if got := joinPath("/a:/b", "/b:/c", ""); got != "/a:/b:/c" {
		t.Errorf("joined %q", got)
	}
}
