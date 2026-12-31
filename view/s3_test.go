package view

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func s3Service(t *testing.T) (*Versta, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OGMA_OFFLINE", "1")
	s := NewStore(dir, nil, nil)
	s.c.Phase = client.Ready
	s.c.Current = &proto.Session{ID: "fixture", Cwd: dir}
	s.c.Settings = &proto.Settings{}
	go func() {
		for job := range s.jobs {
			job()
		}
	}()
	t.Cleanup(func() { close(s.jobs) })
	return NewService(s), dir
}

func s3Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	b, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s %v", args, b, err)
	}
	return strings.TrimSpace(string(b))
}

func s3Write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0700); err != nil {
		t.Fatal(err)
	}
}

func TestS3PullRequestAndReview(t *testing.T) {
	v, dir := s3Service(t)
	bin, remote := t.TempDir(), t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("GH_CALLS", filepath.Join(bin, "calls"))
	s3Write(t, filepath.Join(bin, "gh"), `#!/bin/sh
echo "$1 $2" >> "$GH_CALLS"
case "$1 $2" in
 "pr create") exit 0;;
 "pr view") echo '{"number":12,"url":"https://example.invalid/pr/12","state":"OPEN","statusCheckRollup":[{"conclusion":"SUCCESS"},{"status":"IN_PROGRESS"}]}' ;;
 *) exit 1;;
esac
`)
	s3Git(t, remote, "init", "--bare", "-b", "main")
	git := func(args ...string) string { return s3Git(t, dir, args...) }
	git("init", "-b", "main")
	git("config", "user.name", "fixture")
	git("config", "user.email", "fixture@example.invalid")
	git("remote", "add", "origin", remote)
	path := filepath.Join(dir, "file")
	s3Write(t, path, "broken")
	git("add", "file")
	git("commit", "-qm", "base")
	git("checkout", "-qb", "feature")
	s3Write(t, path, "fixed")
	s := v.s
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.CreateSession(t.Context(), store.Session{ID: s.currentID(), Cwd: dir}); err != nil {
		t.Fatal(err)
	}
	h := &host.Host{Store: db}
	step := func(err error, method string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		select {
		case batch := <-s.out:
			if len(batch) != 1 || batch[0].Method != method {
				t.Fatalf("expected %s, got %+v", method, batch)
			}
			cmd := batch[0]
			result, err := h.Handle(context.Background(), cmd)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(result)
			if err != nil {
				t.Fatal(err)
			}
			if next := s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: data}); len(next) > 0 {
				t.Fatalf("unexpected commands: %+v", next)
			}
		default:
			t.Fatal("no command", method)
		}
	}
	step(v.ShowInspector(true, ScopeUncommitted), proto.MethodWorkspace)
	step(v.ReadDiff("w:"+path), proto.MethodWorkspaceDiff)
	for _, text := range []string{"check", "replace", ""} {
		if err := v.ReviewLine("w:"+path, "new", 1, text); err != nil {
			t.Fatal(err)
		}
		notes := s.remarks[s.currentID()]
		if text == "" && len(notes) != 0 || text != "" && (len(notes) != 1 || notes[0].Text != text) {
			t.Fatal(notes)
		}
	}
	head := git("rev-parse", "HEAD")
	step(v.TestRevision(head, "test \"$(cat file)\" = fixed"), proto.MethodTestCommit)
	if s.c.Workspace.Test.Passed || v.PublishChecked(head) == nil {
		t.Fatal("published failed revision")
	}
	step(v.Commit("repair", false), proto.MethodCommit)
	oldHead := head
	head = git("rev-parse", "HEAD")
	if check, stale := s.c.RevisionCheck(); !stale || check == nil || check.Head != oldHead || check.Passed {
		t.Fatalf("lost the previous revision: %+v stale=%v", check, stale)
	}
	step(v.TestRevision(head, "test \"$(cat file)\" = fixed"), proto.MethodTestCommit)
	if v.PublishChecked(head) == nil {
		t.Fatal("published before rechecking the workspace")
	}
	s3Write(t, path, "edited in another app")
	step(v.RefreshTestStatus(), proto.MethodWorkspace)
	if pane, _ := s.inspectorView(); !pane.TestStale || !strings.Contains(pane.TestSummary, locales.RevisionRetest()) || pane.PRTitle != "" || v.PublishChecked(head) == nil {
		t.Fatalf("passed with untested edits: %+v", pane)
	}
	s3Write(t, path, "fixed")
	step(v.ShowInspector(true, ScopeUncommitted), proto.MethodWorkspace)
	if pane, _ := s.inspectorView(); pane.TestStale || pane.TestSummary != locales.RevisionPassed(head[:8]) || pane.PRTitle == "" {
		t.Fatalf("did not recognize the tested worktree: %+v", pane)
	}
	step(v.PublishChecked(head), proto.MethodCreatePR)
	calls, err := os.ReadFile(os.Getenv("GH_CALLS"))
	if err != nil || string(calls) != "pr create\npr view\n" {
		t.Fatalf("%q %v", calls, err)
	}
	if pr := s.c.Workspace.PR; pr == nil || pr.Number != 12 || pr.Checks != "pending" || s3Git(t, remote, "rev-parse", "feature") != head {
		t.Fatal(pr)
	}
}

func TestS3Files(t *testing.T) {
	v, dir := s3Service(t)
	s3Git(t, dir, "init", "-b", "main")
	const name = "文档 1.md"
	s3Write(t, filepath.Join(dir, name), "内容")
	if !slices.Contains(v.SearchFiles("文档"), name) {
		t.Error("missing Unicode file")
	}
	outside := filepath.Join(t.TempDir(), "outside")
	s3Write(t, outside, "private fixture")
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	s3Write(t, filepath.Join(dir, "long.txt"), strings.Repeat("a", maxFileBytes+1))
	s3Write(t, filepath.Join(dir, "image.png"), string(png))
	if err := v.ShowInspectorTab(TabFiles); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"link", "long.txt", "image.png", name} {
		if err := v.PickFile(path); err != nil {
			t.Fatal(err)
		}
		pane, _ := v.s.inspectorView()
		f := pane.Tree.File
		if f == nil {
			t.Fatal(path)
		}
		switch path {
		case "link":
			if len(f.Lines) > 0 || f.ImageData != "" {
				t.Error("outside file previewed")
			}
		case "long.txt":
			if len(f.Lines) == 0 || len(f.Lines[0]) != maxFileBytes || f.Note == "" {
				t.Error("long line lost")
			}
		case "image.png":
			if !strings.HasPrefix(f.ImageData, "data:image/png;") {
				t.Fatal("image")
			}
		default:
			if matches, err := v.FindInFile(name, "内容", false, false, false); err != nil || len(matches.Matches) != 1 {
				t.Fatal(matches, err)
			}
		}
	}
	bin := t.TempDir()
	old := hasApp
	hasApp = func(string) bool { return true }
	defer func() { hasApp = old }()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OPEN_LOG", filepath.Join(bin, "args"))
	s3Write(t, filepath.Join(bin, "open"), "#!/bin/sh\necho \"$3\" > \"$OPEN_LOG\"\n")
	if err := v.OpenFileInEditor(name); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(os.Getenv("OPEN_LOG")); err != nil || strings.TrimSpace(string(b)) != filepath.Join(dir, name) {
		t.Fatal(string(b), err)
	}
}

func TestS3Terminal(t *testing.T) {
	v, dir := s3Service(t)
	t.Setenv("SHELL", "/bin/sh")
	t.Setenv("ENV", "")
	t.Setenv("HISTFILE", "/dev/null")
	v.s.InitTerminals(filepath.Join(dir, "tabs.json"))
	defer v.s.CloseTerminals()
	for _, op := range []string{"open", "new"} {
		if err := v.TerminalAction(op, ""); err != nil {
			t.Fatal(err)
		}
	}
	p := v.s.terminalPane()
	if len(p.Tabs) != 2 {
		t.Fatal(p)
	}
	if err := v.TerminalResize(p.Active, 100, 28); err != nil {
		t.Fatal(err)
	}
	if err := v.TerminalInput(p.Active, "printf 'result-%s\\n' ok; exit 7\n"); err != nil {
		t.Fatal(err)
	}
	var offset int64
	var data strings.Builder
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		out := v.TerminalRead(p.Active, offset)
		b, err := base64.StdEncoding.DecodeString(out.Data)
		if err != nil {
			t.Fatal(err)
		}
		data.Write(b)
		offset = out.Offset
		if out.Exited {
			if !strings.Contains(data.String(), "result-ok") {
				t.Fatal(data.String())
			}
			return
		}
	}
	t.Fatal("missing terminal exit")
}

func TestShowEditDiff(t *testing.T) {
	v, dir := s3Service(t)
	s := v.s
	s.page = PageSession
	s.insp.tab = TabFiles
	if v.ShowEditDiff("previous", "a", 1) == nil {
		t.Fatal("stale session")
	}
	for i := 1; i <= 2; i++ {
		if err := v.ShowEditDiff("fixture", filepath.Join(dir, "a"), 42); err != nil {
			t.Fatal(err)
		}
		cmd := (<-s.out)[0]
		if cmd.Method != proto.MethodChangesList {
			t.Fatal(cmd.Method)
		}
		raw, _ := json.Marshal([]proto.ChangeTurn{{TurnSeq: 42, Files: []proto.ChangeFile{{Path: filepath.Join(dir, "a")}}}})
		s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: raw})
		insp, files := s.inspectorView()
		if insp == nil || insp.Tab != TabChanges || insp.Scope != ScopeSession || insp.JumpRev != i || insp.JumpTurn != 42 || insp.JumpPath != "a" || len(files) != 1 || files[0].Path != insp.JumpPath {
			t.Fatal(insp, files)
		}
	}
}

// Looking up a PR by hand says why there is none.
func TestLookupPRSaysWhy(t *testing.T) {
	for missing, want := range map[string]string{proto.PRNone: locales.PrNone(), proto.PRNoGH: locales.PrNoGH(), "HTTP 401": locales.PrLookupFailed("HTTP 401")} {
		v, _ := s3Service(t)
		v.s.c.Workspace.Branch = "feature"
		if err := v.LookupPR(); err != nil {
			t.Fatal(err)
		}
		cmd, before := (<-v.s.out)[0], len(v.s.c.Entries)
		raw, _ := json.Marshal(proto.PRReading{Branch: "feature", Missing: missing})
		v.s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: raw})
		got := ""
		if es := v.s.c.Entries; len(es) > before {
			got = es[len(es)-1].Text
		}
		if got != want {
			t.Errorf("%q says %q, want %q", missing, got, want)
		}
	}
}

func TestInspectorMergePR(t *testing.T) {
	v, _ := s3Service(t)
	s := v.s
	s.page = PageSession
	s.insp.open = true
	s.insp.scope = ScopeUncommitted
	s.c.Workspace.Branch, s.c.Workspace.Head = "feature", "abc"
	if err := v.LookupPR(); err != nil {
		t.Fatal(err)
	}
	cmd := (<-s.out)[0]
	if cmd.Method != proto.MethodReadPR {
		t.Fatal(cmd)
	}
	const url = "https://github.com/example/demo/pull/7"
	raw, _ := json.Marshal(proto.PRReading{Branch: "feature", PR: &proto.PullRequest{Number: 7, URL: url, State: "open", Head: "abc"}})
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: raw})
	insp, _ := s.inspectorView()
	if insp.MergeHead != "abc" || v.MergePR(url, "old", "merge") == nil || v.MergePR(url, "abc", "other") == nil {
		t.Fatal(insp)
	}
	if err := v.MergePR(url, "abc", "squash"); err != nil {
		t.Fatal(err)
	}
	cmd = (<-s.out)[0]
	var p proto.MergePR
	if cmd.Method != proto.MethodMergePR || json.Unmarshal(cmd.Params, &p) != nil || p.URL != url || p.Head != "abc" || p.Branch != "feature" || p.SessionID != "fixture" || p.Strategy != "squash" {
		t.Fatal(p)
	}
	if v.MergePR(url, "abc", "merge") == nil {
		t.Fatal("duplicate merge")
	}
	raw, _ = json.Marshal(proto.MergeResult{Session: *s.c.Current})
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: raw})
	insp, _ = s.inspectorView()
	if insp.MergeHead != "" || insp.Merging || insp.PRState != "merged" {
		t.Fatal(insp)
	}
}

func TestDropFolderFromNoProject(t *testing.T) {
	v, project := s3Service(t)
	dir, err := noProjectDir()
	if err != nil {
		t.Fatal(err)
	}
	v.s.c.Cwd, v.s.c.Current.Cwd = dir, dir
	file := filepath.Join(project, "中文文档.txt")
	if err := os.WriteFile(file, []byte("内容"), 0600); err != nil {
		t.Fatal(err)
	}
	if ok, err := v.DropFolder([]string{file}); err != nil || ok {
		t.Fatalf("file changed project: %v %v", ok, err)
	}
	if ok, err := v.DropFolder([]string{file, project}); err != nil || !ok || v.s.c.Cwd != project {
		t.Fatalf("drop from scratch: %v %v cwd=%q", ok, err, v.s.c.Cwd)
	}
	if ok, err := v.DropFolder([]string{t.TempDir()}); err != nil || ok || v.s.c.Cwd != project {
		t.Fatalf("replaced active project: %v %v", ok, err)
	}
}
