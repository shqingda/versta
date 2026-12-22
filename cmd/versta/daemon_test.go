package main

import (
	"context"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/daemon"
)

type quietKernel struct{}

func (quietKernel) Serve(_ context.Context, r io.Reader, _ io.Writer) error {
	_, err := io.Copy(io.Discard, r)
	return err
}

func TestTakesOverFromAnotherBuild(t *testing.T) {
	demo, err := os.MkdirTemp("/tmp", "versta-take-*") // a socket's path is short
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(demo)
	t.Setenv("VERSTA_PREVIEW_APP_ID", "")
	start := func(version string, running int) *daemon.Server {
		t.Helper()
		d := daemon.NewServer(daemonSocketPath(demo), version, quietKernel{}, nil)
		d.Idle.SetActivity(running, 0, 0, 1) // an automation is no reason to keep it
		if err := d.Start(t.Context()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { d.Close() })
		return d
	}

	// "1" is what every build up to 0.1.2 said.
	start("1", 1)
	k, err := ensureDaemonRunning(demo)
	if err != nil || k.Version != "1" {
		t.Fatalf("a background at work: %+v, %v", k, err)
	}
	if err := quitDaemon(demo, false); err != nil {
		t.Fatalf("quit another build's background: %v", err)
	}

	start("1", 0)
	keep, err := takeOver(t.Context(), daemonSocketPath(demo), runningVersion(t.Context(), demo))
	if err != nil || keep != "" {
		t.Fatalf("an idle background: %q, %v", keep, err)
	}
	if c, err := net.Dial("unix", daemonSocketPath(demo)); err == nil {
		c.Close()
		t.Fatal("the idle background still answers")
	}

	start(previewVersion+"other", 0)
	if _, err := ensureDaemonRunning(demo); err == nil {
		t.Fatal("took a preview's background")
	}
	if c, err := net.Dial("unix", daemonSocketPath(demo)); err != nil {
		t.Fatal("stopped a preview's background")
	} else {
		c.Close()
	}
}

func TestBuildsHaveTheirOwnVersion(t *testing.T) {
	t.Setenv("VERSTA_PREVIEW_APP_ID", "")
	v := daemonVersion("")
	if v == "1" || strings.HasPrefix(v, previewVersion) || v != daemonVersion("") {
		t.Fatalf("version %q", v)
	}
	dir := t.TempDir()
	build := func(name, text string) string {
		t.Helper()
		src, bin := filepath.Join(dir, name+".go"), filepath.Join(dir, name)
		if err := os.WriteFile(src, []byte("package main\nfunc main() { println(\""+text+"\") }\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("go", "build", "-o", bin, src).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return executableID(bin)
	}
	if a, b := build("a", "one"), build("b", "two"); a == "" || a == b {
		t.Fatalf("two builds are %q and %q", a, b)
	}
}

// A background that ends at once is reported soon, with where its log is.
func TestBackgroundThatDoesNotStart(t *testing.T) {
	demo := t.TempDir() // the test binary is what starts: it does not know --daemon
	start := time.Now()
	_, err := ensureDaemonRunning(demo)
	if err == nil || !strings.Contains(err.Error(), "runtime.log") || time.Since(start) > 20*time.Second {
		t.Fatalf("%v after %v", err, time.Since(start))
	}
}
