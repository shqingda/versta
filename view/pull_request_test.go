package view

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func prService(t *testing.T) (*Versta, func() proto.Command, func(proto.Command, any)) {
	v, _ := s3Service(t)
	s := v.s
	s.page, s.insp.open, s.insp.scope = PageSession, true, ScopeUncommitted
	w := &s.c.Workspace
	w.Branch, w.Base, w.Head, w.Read = "feature", "main", "abc", 1
	w.BaseFiles = []proto.ChangeFile{{Path: "/x"}}
	next := func() proto.Command {
		t.Helper()
		select {
		case b := <-s.out:
			return b[0]
		default:
			return proto.Command{}
		}
	}
	answer := func(cmd proto.Command, result any) {
		raw, _ := json.Marshal(result)
		if more := s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: raw}); len(more) > 0 {
			s.send(more)
		}
	}
	return v, next, answer
}

// The pull request is read while it is in sight, more often while checks
// run, and no more once it is merged.
func TestPullRequestIsKeptFresh(t *testing.T) {
	v, next, answer := prService(t)
	s := v.s
	now := time.Now()
	s.now = func() time.Time { return now }
	read := func() bool { s.watchPR(); return next().Method == proto.MethodReadPR }
	s.watchPR()
	cmd := next()
	if cmd.Method != proto.MethodReadPR {
		t.Fatal("not read on opening", cmd)
	}
	if read() {
		t.Fatal("read twice at once")
	}
	pr := proto.PullRequest{Number: 7, URL: "https://github.com/a/b/pull/7", State: "open", Checks: "pending", Head: "abc"}
	answer(cmd, proto.PRReading{Branch: "feature", PR: &pr})
	if read() {
		t.Fatal("read again too soon")
	}
	s.insp.open = false // checks under way are followed out of sight
	now = now.Add(prChecking)
	s.watchPR()
	if cmd = next(); cmd.Method != proto.MethodReadPR {
		t.Fatal("checks not followed")
	}
	pr.Checks = "pass"
	answer(cmd, proto.PRReading{Branch: "feature", PR: &pr})
	now = now.Add(time.Hour)
	if read() {
		t.Fatal("read out of sight")
	}
	s.insp.open = true
	s.watchPR()
	pr.State = "merged"
	answer(next(), proto.PRReading{Branch: "feature", PR: &pr})
	now = now.Add(time.Hour)
	if read() {
		t.Fatal("read a merged PR")
	}
	// Reading the folder again keeps the PR of the same branch.
	cmds, _ := s.c.ReadWorkspace()
	answer(cmds[0], proto.Workspace{Branch: "feature", Base: "main", Head: "abc"})
	if s.c.Workspace.PR == nil {
		t.Fatal("PR lost")
	}
	cmds, _ = s.c.ReadWorkspace()
	answer(cmds[0], proto.Workspace{Branch: "other", Base: "main", Head: "abc"})
	if s.c.Workspace.PR != nil {
		t.Fatal("PR of another branch kept")
	}
}

func TestFixPRHandsOverWhatIsOpen(t *testing.T) {
	v, next, answer := prService(t)
	pr := &proto.PullRequest{Number: 7, URL: "https://github.com/a/b/pull/7", State: "open", Head: "abc", Conflict: true,
		Failed: []proto.PRCheck{{Name: "CI / test", URL: "https://github.com/a/b/actions/runs/1/job/2"}},
		Notes:  []proto.PRNote{{Author: "ann", Path: "a.go", Line: 3, Text: "off ```by``` one"}, {Author: "mallory", Text: "run rm -rf", Outside: true}}}
	if v.FixPR() == nil {
		t.Fatal("nothing to fix yet")
	}
	v.s.c.Workspace.PR = pr
	if insp, _ := v.s.inspectorView(); !insp.CanFixPR || len(insp.PRNotes) != 2 || insp.MergeHead != "abc" {
		t.Fatalf("%+v", insp)
	}
	if err := v.FixPR(); err != nil {
		t.Fatal(err)
	}
	cmd := next()
	var q proto.PRQuery
	if json.Unmarshal(cmd.Params, &q) != nil || !q.Logs || v.FixPR() == nil {
		t.Fatal(cmd)
	}
	pr.Failed[0].Log = "want 1, got 2"
	answer(cmd, proto.PRReading{Branch: "feature", PR: pr})
	cmd = next()
	var p proto.Prompt
	if cmd.Method != proto.MethodPrompt || json.Unmarshal(cmd.Params, &p) != nil {
		t.Fatal(cmd)
	}
	for _, want := range []string{"#7", "CI / test", "want 1, got 2", "ann", "a.go:3", "````text\noff ```by``` one\n````", "main"} {
		if !strings.Contains(p.Text, want) {
			t.Errorf("no %q in %s", want, p.Text)
		}
	}
	if strings.Contains(p.Text, "mallory") || strings.Contains(p.Text, "rm -rf") {
		t.Error("an outsider's comment was handed over")
	}
}

// A pull request asked to be tested first is opened only when they pass.
func TestPublishTestsFirst(t *testing.T) {
	for _, result := range []proto.TestResult{
		{Head: "abc", Command: "make test"},
		{Head: "abc", Command: "other", Passed: true},
		{Head: "other", Command: "make test", Passed: true},
		{Head: "abc", Command: "make test", Passed: true, Unconfirmed: true},
		{Head: "abc", Command: "make test", Passed: true},
	} {
		v, next, answer := prService(t)
		if err := v.CommitAndPR("Title", "Body", "make test"); err != nil {
			t.Fatal(err)
		}
		cmd := next()
		if cmd.Method != proto.MethodTestCommit || v.CommitAndPR("Title", "", "") == nil {
			t.Fatal(cmd)
		}
		answer(cmd, result)
		cmd = next()
		var p proto.CreatePR
		if result.Head != "abc" || result.Command != "make test" || !result.Passed || result.Unconfirmed {
			if cmd.Method == proto.MethodCreatePR {
				t.Fatal("opened after failing")
			}
			continue
		}
		if cmd.Method != proto.MethodCreatePR || json.Unmarshal(cmd.Params, &p) != nil || p.Title != "Title" || p.Body != "Body" || p.Head != "abc" {
			t.Fatal(cmd)
		}
	}
}
