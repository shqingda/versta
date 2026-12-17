package ogma_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestMergePRWorktree(t *testing.T) {
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "init", "-b", "main")
	gitIn(t, work, "commit", "--allow-empty", "-m", "base")
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	const gh = `#!/bin/sh
set -eu
head=$(git rev-parse HEAD)
branch=$(git symbolic-ref --short HEAD)
case "$1" in
pr) printf '{"url":"https://github.com/example/demo/pull/7","state":"OPEN","headRefOid":"%s","headRefName":"%s"}' "$head" "$branch" ;;
api) test "$*" = "api --hostname github.com --method PUT repos/example/demo/pulls/7/merge -f sha=$head -f merge_method=$STRATEGY"
 echo "$RESPONSE" ;;
*) exit 1;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "gh"), []byte(gh), 0700); err != nil {
		t.Fatal(err)
	}
	h := startHarness(t, work)
	for _, strategy := range []string{"merge", "squash"} {
		t.Setenv("STRATEGY", strategy)
		var x proto.Session
		h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Worktree: true}, &x)
		h.turn(x.ID, "write feature.txt feature")
		gitIn(t, x.Cwd, "add", "feature.txt")
		gitIn(t, x.Cwd, "commit", "-m", "feature")
		p := proto.MergePR{SessionID: x.ID, URL: "https://github.com/example/demo/pull/7", Strategy: strategy, Branch: gitIn(t, x.Cwd, "symbolic-ref", "--short", "HEAD"), Head: "stale"}
		t.Setenv("RESPONSE", `{"merged":true}`)
		if _, fail := h.try(proto.MethodMergePR, p, nil); fail == nil {
			t.Fatal("accepted stale HEAD")
		}
		p.Head = gitIn(t, x.Cwd, "rev-parse", "HEAD")
		t.Setenv("RESPONSE", `{"merged":false}`)
		if _, fail := h.try(proto.MethodMergePR, p, nil); fail == nil {
			t.Fatal("accepted unconfirmed merge")
		}
		holds(t, filepath.Join(x.Cwd, "feature.txt"), "feature\n")
		t.Setenv("RESPONSE", `{"merged":true}`)
		if strategy == "merge" {
			h.turn(x.ID, "write local.txt keep")
		}
		var r proto.MergeResult
		h.call(proto.MethodMergePR, p, &r)
		if strategy == "merge" {
			if r.Warning == "" || !r.Session.Worktree {
				t.Fatal(r)
			}
			holds(t, filepath.Join(x.Cwd, "local.txt"), "keep\n")
			continue
		}
		if r.Warning != "" || r.Session.Worktree || r.Session.Cwd != work {
			t.Fatal(r)
		}
		if _, err := os.Stat(x.Cwd); !os.IsNotExist(err) {
			t.Fatal("worktree retained", err)
		}
		if _, err := os.Stat(filepath.Join(work, "feature.txt")); !os.IsNotExist(err) {
			t.Fatal("replayed changes", err)
		}
		h.turn(x.ID, "write next.txt home")
		holds(t, filepath.Join(work, "next.txt"), "home\n")
	}
}
