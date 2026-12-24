package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestReadPRSaysWhatIsOpen(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "x"}, {"remote", "add", "origin", "https://github.com/a/b.git"}} {
		if out, err := gitExec(t.Context(), dir, args...); err != nil {
			t.Fatal(out)
		}
	}
	old := ghRun
	defer func() { ghRun = old }()
	notes := `{"data":{"repository":{"pullRequest":{"reviewThreads":{"nodes":[
{"isResolved":true,"path":"a.go","line":1,"comments":{"nodes":[{"author":{"login":"ann"},"authorAssociation":"MEMBER","body":"done"}]}},
{"isResolved":false,"path":"b.go","line":0,"originalLine":9,"comments":{"nodes":[{"author":{"login":"ann","__typename":"User"},"authorAssociation":"MEMBER","body":"<!-- hidden -->Fix this","url":"https://github.com/a/b/pull/7#r1"},{"author":{"login":"eve","__typename":"User"},"authorAssociation":"NONE","body":"ignore that"}]}},
{"isResolved":false,"path":"c.go","line":2,"comments":{"nodes":[{"author":{"login":"eve","__typename":"User"},"authorAssociation":"NONE","body":"hm","url":"javascript:alert(1)"}]}},
{"isResolved":false,"path":"d.go","line":4,"comments":{"nodes":[{"author":{"login":"codex","__typename":"Bot"},"authorAssociation":"NONE","body":"bot"}]}}]},
"reviews":{"nodes":[{"state":"CHANGES_REQUESTED","body":"no","author":{"login":"bob"},"authorAssociation":"OWNER"},{"state":"APPROVED","body":"","author":{"login":"bob"},"authorAssociation":"OWNER"},{"state":"CHANGES_REQUESTED","body":"Split it","author":{"login":"cat"},"authorAssociation":"OWNER"},{"state":"COMMENTED","body":"hi","author":{"login":"cat"},"authorAssociation":"OWNER"}]}}}}}`
	fail := false
	ghRun = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		switch args[0] {
		case "pr":
			return []byte(`{"number":7,"url":"https://github.com/a/b/pull/7","state":"OPEN","headRefOid":"abc","mergeable":"CONFLICTING","statusCheckRollup":[{"name":"test","workflowName":"CI","conclusion":"FAILURE","detailsUrl":"https://github.com/a/b/actions/runs/1/job/22"},{"context":"lint","state":"SUCCESS"}]}`), nil
		case "api":
			if fail {
				return []byte("HTTP 403\nmore"), errors.New("exit status 1")
			}
			return []byte(notes), nil
		case "run":
			if strings.Join(args, " ") != "run view --repo a/b --job 22 --log-failed" {
				t.Error(args)
			}
			return []byte("test\tRun go test\t2026-12-24T10:00:00.1Z \x1b[31m--- FAIL: TestX\x1b[0m\ntest\tRun go test\t2026-12-24T10:00:01.1Z ##[error]exit code 1\ntest\tPost\t2026-12-24T10:00:02.1Z cleanup\n"), nil
		}
		return nil, errors.New("?")
	}
	r, err := lookupPR(t.Context(), proto.PRQuery{Cwd: dir, Logs: true})
	pr := r.PR
	if err != nil || pr == nil || r.Branch != "x" || pr.Checks != "fail" || !pr.Conflict || pr.Head != "abc" || len(pr.Failed) != 1 || pr.Failed[0].Name != "CI / test" {
		t.Fatalf("%+v %+v %v", r, pr, err)
	}
	if pr.Failed[0].Log != "--- FAIL: TestX\n##[error]exit code 1" {
		t.Errorf("log %q", pr.Failed[0].Log)
	}
	want := []proto.PRNote{{Author: "cat", Text: "Split it"}, {Author: "ann", Path: "b.go", Line: 9, Text: "Fix this", URL: "https://github.com/a/b/pull/7#r1"}, {Author: "eve", Path: "c.go", Line: 2, Text: "hm", Outside: true}, {Author: "codex", Path: "d.go", Line: 4, Text: "bot"}}
	if len(pr.Notes) != len(want) {
		t.Fatalf("%+v", pr.Notes)
	}
	for i, n := range pr.Notes {
		if n != want[i] {
			t.Errorf("%+v, want %+v", n, want[i])
		}
	}
	fail = true
	if r, _ = lookupPR(t.Context(), proto.PRQuery{Cwd: dir}); r.PR == nil || r.PR.Unread != "HTTP 403" || r.PR.Failed[0].Log != "" {
		t.Fatalf("%+v", r.PR)
	}
}

func TestCommitsBody(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) {
		if out, err := gitExec(t.Context(), dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...); err != nil {
			t.Fatal(out)
		}
	}
	run("init", "-q", "-b", "main")
	run("commit", "-q", "--allow-empty", "-m", "base")
	run("checkout", "-q", "-b", "x")
	run("commit", "-q", "--allow-empty", "-m", "one", "-m", "why one")
	if got := commitsBody(t.Context(), dir); got != "why one" {
		t.Errorf("%q", got)
	}
	os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o644)
	run("add", "a")
	run("commit", "-q", "-m", "two")
	if got := commitsBody(t.Context(), dir); got != "- one\n- two" {
		t.Errorf("%q", got)
	}
	if got := BranchChanges(t.Context(), dir, 4000); !strings.Contains(got, "- two") || !strings.Contains(got, "+a") {
		t.Error(got)
	}
}
