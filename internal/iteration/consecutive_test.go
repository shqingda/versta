package iteration

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// Each promoted daemon must perform the next edit through Ogma, on the same
// session. The test driver only builds and verifies the disposable candidates.
func TestA13OfflineIterations(t *testing.T) {
	root := os.Getenv("A13_ROOT")
	if root == "" {
		t.Skip("use scripts/verify-a13.sh")
	}
	if os.Getenv("OGMA_OFFLINE") != "1" || filepath.Dir(root) != "/tmp" || !strings.HasPrefix(filepath.Base(root), "v13.") || os.Getenv("HOME") != filepath.Join(root, "home") {
		t.Fatal("expected private offline root")
	}
	src := filepath.Join(root, "versta")
	entry := filepath.Join(src, "cmd/versta/main.go")
	read := func() []byte {
		b, err := os.ReadFile(entry)
		check(t, err)
		return b
	}
	want := read()
	config := func(id string) host.IsolatedPreviewConfig {
		cfg, err := host.BuildIsolatedPreviewConfig(root, id, nil)
		check(t, err)
		cfg.Env["VERSTA_DEMO_FIXTURE"] = filepath.Join(src, "ogma/testdata/fixture.mjs")
		cfg.Env["VERSTA_OGMA_CMD"] = root + "/runtime/bin/bun --smol " + root + "/runtime/ogma.mjs"
		return cfg
	}
	build := func(round int) slot {
		cfg := config(fmt.Sprintf("round-%d", round))
		bin := filepath.Join(cfg.RootDir, "versta")
		run(t, src, "go", "test", "-count=1", "./cmd/versta")
		run(t, src, "go", "build", "-trimpath", "-o", bin, "./cmd/versta")
		// Invalid launches must fail before main opens any store.
		help := func(key, value string) *exec.Cmd {
			cmd := exec.CommandContext(t.Context(), bin, "--help")
			for k, v := range cfg.Env {
				if k == key {
					v = value
				}
				cmd.Env = append(cmd.Env, k+"="+v)
			}
			return cmd
		}
		for k, v := range map[string]string{
			"HOME":                  filepath.Join(root, "home"),
			"VERSTA_DEMO":           "",
			"VERSTA_DEMO_MODE":      "real",
			"VERSTA_PREVIEW_APP_ID": "production",
			"OGMA_OFFLINE":          "0",
		} {
			var exit *exec.ExitError
			if !errors.As(help(k, v).Run(), &exit) || exit.ExitCode() != 78 {
				t.Fatalf("preview accepted invalid %s", k)
			}
		}
		cmd := help("", "")
		out, err := cmd.Output()
		check(t, err)
		if !bytes.Contains(want, bytes.TrimSpace(out)) || !bytes.HasPrefix(out, []byte("Usage: versta ")) {
			t.Fatalf("unexpected help %q", out)
		}
		t.Logf("build %d: %s", round, bytes.TrimSpace(out))
		return slot{cfg, bin}
	}
	current := build(0)
	check(t, activate(root, current))
	var session proto.Session
	for i, edit := range [][2]string{{"[directory", "[project-directory"}, {"[project-directory", "[project-directory|-h|--help"}} {
		old, next := edit[0], edit[1]
		if bytes.Count(want, []byte(old)) != 1 {
			t.Fatal("review CLI fixture")
		}
		check(t, current.activeProbe(t.Context(), root, func(c client) error {
			if i == 0 {
				if err := c.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: src, Title: "A13", Mode: "full"}, &session); err != nil {
					return err
				}
			}
			p := proto.Prompt{SessionID: session.ID, Text: "edit cmd/versta/main.go " + old + " " + next}
			return c.exchange(proto.MethodPrompt, p, nil, "tool said: Updated")
		}))
		want = bytes.Replace(want, []byte(old), []byte(next), 1)
		if !bytes.Equal(read(), want) {
			t.Fatalf("round %d: wrong source after edit", i+1)
		}
		check(t, current.activeProbe(t.Context(), root, func(c client) error {
			return c.call(proto.MethodDraftSet, proto.DraftSet{SessionID: session.ID, Text: "continue S4"}, nil)
		}))
		backup := filepath.Join(root, fmt.Sprintf("round-%d.db", i))
		check(t, backupDB(current.DBPath, backup))
		candidate := build(i + 1)
		db, err := os.ReadFile(backup)
		check(t, err)
		restore := func(s slot) {
			check(t, os.WriteFile(s.DBPath, db, 0600))
			check(t, os.CopyFS(filepath.Join(s.DataDir, "ogma"), os.DirFS(filepath.Join(current.DataDir, "ogma"))))
		}
		// Preview traffic must not appear in the promoted session.
		preview := slot{config(fmt.Sprintf("preview-%d", i+1)), candidate.binary}
		restore(preview)
		hash, err := digest(src, candidate.binary, backup)
		check(t, err)
		check(t, preview.probe(t.Context(), resume(session.ID, true)))
		restore(candidate)
		actual, err := digest(src, candidate.binary, backup)
		check(t, err)
		pre := host.SwitchPrecheck{ExpectedHash: hash, ActualHash: actual, TestsPassed: true, DBCompatible: true, BackupPath: backup}
		check(t, switchOffline(t.Context(), root, current, candidate, pre, session.ID))
		t.Logf("round %d: validated, backed up, resumed and activated %s", i+1, hash)
		current = candidate
	}
}
