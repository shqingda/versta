package iteration

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/daemon"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// TestS7Daemon exercises the desktop handshake against a private offline kernel.
// Neither the socket nor the PID of the running desktop is used.
func TestS7Daemon(t *testing.T) {
	bin := os.Getenv("S7_DESKTOP")
	if bin == "" {
		t.Skip("use scripts/verify-s7.sh")
	}
	if os.Getenv("OGMA_OFFLINE") != "1" {
		t.Fatal("offline only")
	}
	cfg, err := host.BuildIsolatedPreviewConfig(os.TempDir(), "s7", nil)
	check(t, err)
	defer os.RemoveAll(cfg.RootDir)
	cfg.Env["VERSTA_DEMO_FIXTURE"], err = filepath.Abs("../../ogma/testdata/fixture.mjs")
	check(t, err)
	cfg.Env["VERSTA_E2E_OGMA"] = os.Getenv("VERSTA_E2E_OGMA")
	if agent := os.Getenv("S7_AGENT"); agent != "" {
		cfg.Env["VERSTA_OGMA_CMD"] = agent
	}
	s := slot{cfg, bin}
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--daemon")
	cmd.Dir = cfg.RootDir
	for k, v := range cfg.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stderr = os.Stderr
	started := time.Now()
	check(t, cmd.Start())
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait(); close(exited) }()
	defer func() { cancel(); <-exited }()
	pid := cmd.Process.Pid
	version := "1/" + cfg.AppID
	for {
		if cmd.Process.Signal(syscall.Signal(0)) != nil {
			t.Fatal("daemon exited before socket creation")
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		if _, err := os.Stat(cfg.SocketPath); err == nil {
			break
		}
		time.Sleep(time.Millisecond)
	}
	ready := func(c client) error { return nil }
	check(t, s.connect(pid, ready))
	logTime := func(k string, at time.Time) { t.Logf("%s=%.2fms", k, float64(time.Since(at))/1e6) }
	logTime("daemon_ready", started)
	rss := func(pid int) float64 {
		b, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "rss=").Output()
		check(t, err)
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		check(t, err)
		return float64(n) / 1024
	}
	time.Sleep(time.Second)
	t.Logf("empty=%.2fMiB", rss(pid))
	at := time.Now()
	check(t, s.connect(pid, ready))
	logTime("reconnect", at)
	check(t, s.connect(pid, func(c client) error {
		var session proto.Session
		at := time.Now()
		if err := c.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: cfg.RootDir, Title: "S7"}, &session); err != nil {
			return err
		}
		for i := range 3 {
			if err := c.call(proto.MethodPrompt, proto.Prompt{SessionID: session.ID, Text: fmt.Sprintf("sample-%d", i)}, nil); err != nil {
				return err
			}
			logTime(fmt.Sprintf("answer_%d", i), at)
			at = time.Now()
		}
		return nil
	}))
	time.Sleep(10 * time.Second)
	data, err := exec.Command("pgrep", "-P", strconv.Itoa(pid)).Output()
	check(t, err)
	total := rss(pid)
	t.Logf("daemon=%.2fMiB", total)
	for _, id := range strings.Fields(string(data)) {
		child, err := strconv.Atoi(id)
		check(t, err)
		mb := rss(child)
		t.Logf("child=%.2fMiB", mb)
		total += mb
	}
	t.Logf("sum=%.2fMiB", total)
	check(t, daemon.RequestShutdown(ctx, cfg.SocketPath, version))
	check(t, <-exited)
}
