// Package iteration rehearses upgrades only in a disposable, offline installation.
package iteration

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/host"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), args[0], args[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	start := time.Now()
	check(t, cmd.Run())
	t.Log(args, time.Since(start))
}

type project map[string]string

func loadProject(t *testing.T, path string) project {
	b, err := os.ReadFile(path)
	check(t, err)
	var p project
	check(t, json.Unmarshal(b, &p))
	seen := map[string]bool{}
	for _, name := range []string{"versta", "ogma", "acp-go"} {
		dir := p[name]
		if dir == "" || len(p) != 3 {
			t.Fatal("expected versta, ogma and acp-go")
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(filepath.Dir(path), dir)
		}
		dir, err = filepath.EvalSymlinks(dir)
		check(t, err)
		top, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
		check(t, err)
		if string(bytes.TrimSpace(top)) != dir || seen[dir] {
			t.Fatal("expected distinct repository roots", dir)
		}
		seen[dir] = true
		p[name] = dir
	}
	return p
}

// Include the actual bytes fed to the compiler even for assume-unchanged files.
// No Git metadata, ignored user configuration or inherited package credentials.
func (p project) snapshot(t *testing.T, dest string) string {
	h := sha256.New()
	for _, name := range []string{"versta", "ogma", "acp-go"} {
		dir := p[name]
		files, err := exec.Command("git", "-C", dir, "ls-files", "--cached", "--others", "--exclude-standard", "-z").Output()
		check(t, err)
		root, err := os.OpenRoot(dir)
		check(t, err)
		defer root.Close()
		for raw := range bytes.SplitSeq(files, []byte{0}) {
			rel := string(raw)
			base := filepath.Base(rel)
			if base == ".env" || strings.HasPrefix(base, ".env.") || base == ".netrc" || base == "credentials" || base == "id_rsa" || base == "id_ed25519" || strings.HasSuffix(base, ".key") {
				t.Fatal("exclude sensitive files from candidate", rel)
			}
			if rel == "" || base == ".npmrc" {
				continue
			}
			info, err := root.Lstat(rel)
			if os.IsNotExist(err) {
				continue
			}
			check(t, err)
			if !info.Mode().IsRegular() {
				t.Fatal("unsupported source", rel)
			}
			data, err := root.ReadFile(rel)
			check(t, err)
			fmt.Fprintf(h, "%s\x00%s\x00%o\x00%x", name, rel, info.Mode(), sha256.Sum256(data))
			if dest != "" {
				path := filepath.Join(dest, name, rel)
				check(t, os.MkdirAll(filepath.Dir(path), 0700))
				check(t, os.WriteFile(path, data, info.Mode().Perm()))
			}
		}
		// Refuse a modified package configuration before computing dirty-file hashes.
		run(t, dir, "git", "diff", "--no-ext-diff", "--quiet", "HEAD", "--", ".npmrc")
		fp, err := host.ComputeRepoFingerprint(t.Context(), name, dir)
		check(t, err)
		check(t, json.NewEncoder(h).Encode(fp))
		if dest != "" {
			t.Log(name, fp.Head, fp.ContentHash, fp.Dirty)
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func digest(paths ...string) (string, error) {
	h := sha256.New()
	for _, path := range paths {
		err := filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("unexpected artifact %s", file)
			}
			f, err := os.Open(file)
			if err != nil {
				return err
			}
			defer f.Close()
			sum := sha256.New()
			if _, err := io.Copy(sum, f); err != nil {
				return err
			}
			rel, err := filepath.Rel(path, file)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "%s/%s\x00%x", filepath.Base(path), rel, sum.Sum(nil))
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func TestOfflineIteration(t *testing.T) {
	path := os.Getenv("S4_PROJECT")
	if path == "" {
		t.Skip("use scripts/verify-s4.sh")
	}
	if os.Getenv("OGMA_OFFLINE") != "1" || !filepath.IsAbs(path) {
		t.Fatal("use offline wrapper with absolute project path")
	}
	p := loadProject(t, path)
	root := t.TempDir()
	v, o, a := filepath.Join(root, "versta"), filepath.Join(root, "ogma"), filepath.Join(root, "acp-go")
	source := p.snapshot(t, root)
	for _, name := range []string{"versta", "ogma"} {
		deps := []string{filepath.Join(p[name], "node_modules")}
		more, err := filepath.Glob(filepath.Join(p[name], "packages", "*", "node_modules"))
		check(t, err)
		for _, dep := range append(deps, more...) {
			rel, err := filepath.Rel(p[name], dep)
			check(t, err)
			run(t, root, "cp", "-R", dep, filepath.Join(root, name, rel))
		}
	}
	run(t, o, "node", "scripts/build.mjs")
	run(t, a, "go", "test", "-race", "./...")
	old, next := filepath.Join(root, "baseline"), filepath.Join(root, "candidate")
	run(t, v, "go", "build", "-o", old, "./cmd/versta")
	run(t, v, "go", "mod", "edit", "-replace=github.com/shqingda/acp-go=../acp-go")
	run(t, v, "./scripts/verify-s0.sh")
	// Recheck the cross-repository boundary independently of the build.
	run(t, v, "go", "test", "-count=1", "./view", "./host", "-run", "TestS3PullRequestAndReview|TestS4ParallelWorktrees|TestPushCreatePRAndChecks")
	run(t, v, "go", "build", "-o", next, "./cmd/versta")
	fixture := filepath.Join(v, "ogma", "testdata", "fixture.mjs")
	artifacts := []string{old, next, fixture, filepath.Join(o, "dist"), filepath.Join(v, "web", "dist")}
	hash, err := digest(artifacts...)
	check(t, err)
	t.Log("source", source, "artifacts", hash)
	verify := func() string {
		got, err := digest(artifacts...)
		check(t, err)
		return loadProject(t, path).snapshot(t, "") + got
	}
	rehearse(t, root, fixture, source+hash, verify)
}
