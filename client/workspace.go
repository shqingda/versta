package client

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Workspace is what the current session's folder is in git, read on
// request: the app asks while BranchStale is set.
type Workspace struct {
	Merging    bool
	Test       *proto.TestResult
	Testing    bool
	testReq    string
	Refreshing bool
	Partial    map[string]proto.PartialFile
	Excluded   map[string]bool
	proto.Workspace
	BranchStale bool
	Failed      string // why the last reading failed
	Committing  bool
	Pushing     bool
	// Diffs are the uncommitted files asked for, HEAD against disk, by
	// path; a new reading of the workspace drops them.
	Diffs map[string]proto.ChangeDiff
	// BaseDiffs are the files of the branch asked for, its base against
	// disk.
	BaseDiffs map[string]proto.ChangeDiff
	Read      int // readings so far, to tell a new one
	req       string
	// Message is a commit message drafted for the files not committed;
	// MessageRead is the reading it was asked for at.
	Message     string
	MessageRead int
	// Body is the pull request's, drafted with its title in Message.
	Body     string
	Drafting bool
	// PRMissing is why the last reading found no PR; ReadingPR and Fixing
	// are a reading under way, and one for the agent to fix what it finds.
	PRMissing string
	ReadingPR bool
	Fixing    bool
}

// PublishPR is a pull request to open: the command to pass first, if any.
type PublishPR struct{ Title, Body, Test string }

// ReadWorkspace reads the current session's folder again; only the
// latest request's answer is kept, and a failure leaves no branch.
func (c *Client) ReadWorkspace() ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	cmd := c.read(proto.MethodWorkspace, proto.WorkspaceQuery{Cwd: c.Current.Cwd, SessionID: c.Current.ID}, nil)
	c.keepWorkspace(cmd.ID)
	return []proto.Command{cmd}, nil
}

// ReadPR reads the branch's pull request. Asked for by hand, it says why
// there is none to show.
func (c *Client) ReadPR(byHand bool) ([]proto.Command, error) {
	if !c.CanAct() || c.Workspace.Branch == "" {
		return nil, ErrNotReady
	}
	return c.readPR(false, func(r proto.PRReading) []proto.Command {
		if !byHand {
			return nil
		}
		switch {
		case r.PR != nil:
			if r.PR.Unread != "" {
				c.notice("fail", "%s", locales.PrNotesFailed(r.PR.Unread))
			}
		case r.Missing == proto.PRNone:
			c.notice("", "%s", locales.PrNone())
		case r.Missing == proto.PRNoGH:
			c.notice("fail", "%s", locales.PrNoGH())
		default:
			c.notice("fail", "%s", locales.PrLookupFailed(r.Missing))
		}
		return nil
	})
}

// readPR keeps the answer when the session and branch are still those
// asked about, and then calls then.
func (c *Client) readPR(logs bool, then func(proto.PRReading) []proto.Command) ([]proto.Command, error) {
	session, w := c.Current.ID, &c.Workspace
	branch := w.Branch
	w.ReadingPR = true
	finish := func(r proto.PRReading) []proto.Command {
		if sessionID(c.Current) != session {
			return nil
		}
		w.ReadingPR, w.Fixing = false, false
		if r.Branch != "" && r.Branch != branch || w.Branch != branch {
			return nil
		}
		if r.PR != nil || r.Missing == proto.PRNone {
			w.PR = r.PR
		}
		w.PRMissing = r.Missing
		return then(r)
	}
	cmd := c.read(proto.MethodReadPR, proto.PRQuery{Cwd: c.Current.Cwd, Logs: logs}, func(raw json.RawMessage) []proto.Command {
		var r proto.PRReading
		_ = json.Unmarshal(raw, &r)
		return finish(r)
	})
	c.pending[cmd.ID].failed = func(e *proto.Error) []proto.Command { return finish(proto.PRReading{Missing: e.Message}) }
	return []proto.Command{cmd}, nil
}

// ToFix is whether the pull request has something for the agent to do.
// What outsiders write is not handed to it.
func (w *Workspace) ToFix() bool {
	return w.PR != nil && w.PR.State == "open" && (len(w.PR.Failed) > 0 || w.PR.Conflict ||
		slices.ContainsFunc(w.PR.Notes, func(n proto.PRNote) bool { return !n.Outside }))
}

// FixPR reads the pull request anew, with what its failed checks printed,
// and has the agent see to it.
func (c *Client) FixPR() ([]proto.Command, error) {
	if !c.CanAct() || c.Busy || c.Workspace.Fixing || !c.Workspace.ToFix() {
		return nil, ErrNotReady
	}
	c.Workspace.Fixing = true
	return c.readPR(true, func(r proto.PRReading) []proto.Command {
		if r.PR == nil {
			c.notice("fail", "%s", locales.PrLookupFailed(r.Missing))
			return nil
		}
		if !c.Workspace.ToFix() {
			c.notice("", "%s", locales.PrNothingToFix())
			return nil
		}
		next, err := c.Prompt(fixPrompt(r.PR, c.Workspace.Base))
		if err != nil {
			c.notice("fail", "%s", err.Error())
		}
		return next
	})
}

// fixPrompt tells the agent what a pull request still lacks.
func fixPrompt(pr *proto.PullRequest, base string) string {
	var b strings.Builder
	b.WriteString(locales.PrFixIntro("#"+strconv.Itoa(pr.Number), pr.URL))
	if pr.Conflict {
		b.WriteString("\n\n" + locales.PrFixConflict(base))
	}
	for _, ch := range pr.Failed {
		b.WriteString("\n\n" + locales.PrFixCheck(ch.Name))
		if ch.URL != "" {
			b.WriteString("\n" + ch.URL)
		}
		if ch.Log != "" {
			b.WriteString("\n" + fenced(ch.Log))
		}
	}
	for _, n := range pr.Notes {
		if n.Outside {
			continue
		}
		at := n.Path
		if at != "" && n.Line > 0 {
			at += ":" + strconv.Itoa(n.Line)
		}
		b.WriteString("\n\n" + locales.PrFixNote(n.Author))
		if at != "" {
			b.WriteString(" " + at)
		}
		b.WriteString("\n" + fenced(n.Text))
	}
	b.WriteString("\n\n" + locales.PrFixEnd())
	return b.String()
}

// fenced is text in a code block that nothing in it can end.
func fenced(text string) string {
	fence := "```"
	for strings.Contains(text, fence) {
		fence += "`"
	}
	return fence + "text\n" + text + "\n" + fence
}

func (c *Client) workspaceAction(method string, params any, failMsg func(string) string) ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	cmd := c.mutate(method, params, nil)
	c.keepWorkspace(cmd.ID)
	session := c.Current.ID
	c.pending[cmd.ID].failed = func(e *proto.Error) []proto.Command {
		c.notice("fail", "%s", failMsg(e.Message))
		// What was read stays, with the message being written, until it is
		// read again.
		if c.Workspace.req == cmd.ID && c.Current != nil && c.Current.ID == session {
			c.Workspace.BranchStale = true
			c.Workspace.Refreshing = false
			c.Workspace.Committing, c.Workspace.Pushing = false, false
		}
		return nil
	}
	return []proto.Command{cmd}, nil
}

// Commit commits everything in the current session's folder.
func (c *Client) Commit(message string) ([]proto.Command, error) { return c.commit(message, nil, "") }

func (w *Workspace) reviewed() map[string]string {
	reviewed := map[string]string{}
	for path, d := range w.Diffs {
		if d.Fingerprint != "" {
			reviewed[path] = d.Fingerprint
		}
	}
	return reviewed
}

func (w *Workspace) SelectedPaths() []string {
	paths := []string{}
	for _, f := range w.Files {
		if !f.Staged && !w.Excluded[f.Path] {
			paths = append(paths, f.Path)
		}
	}
	return paths
}

// CommitSelection commits the files chosen, then pushes ("push").
func (c *Client) CommitSelection(message, then string) ([]proto.Command, error) {
	paths := c.Workspace.SelectedPaths()
	if len(paths) == 0 || c.Workspace.Committing || c.Busy {
		return nil, ErrNotReady
	}
	return c.commit(message, paths, then)
}

// Publish commits the files chosen, if there are any, tests the commit if
// asked to, and opens a pull request.
func (c *Client) Publish(p PublishPR) ([]proto.Command, error) {
	w := &c.Workspace
	if !c.CanAct() || c.Busy || w.Committing || w.Pushing || w.Testing {
		return nil, ErrNotReady
	}
	if paths := w.SelectedPaths(); len(paths) > 0 {
		return c.commitThen(p.Title, paths, func(done proto.Workspace) []proto.Command {
			more, _ := c.publish(p, done.Head, done.Branch)
			return more
		})
	}
	if w.Head == "" {
		return nil, ErrNotReady
	}
	return c.publish(p, w.Head, w.Branch)
}

func (c *Client) publish(p PublishPR, head, branch string) ([]proto.Command, error) {
	if p.Test == "" {
		return c.createPR(p.Title, p.Body, head, branch)
	}
	return c.testThen(head, p.Test, func(r proto.TestResult) []proto.Command {
		if !r.Passed || r.Unconfirmed || c.Workspace.Head != head || c.Workspace.Branch != branch {
			c.notice("fail", "%s", locales.PrTestFailed())
			return nil
		}
		more, _ := c.createPR(p.Title, p.Body, head, branch)
		return more
	})
}

func (c *Client) commit(message string, paths []string, then string) ([]proto.Command, error) {
	return c.commitThen(message, paths, func(proto.Workspace) []proto.Command {
		if then != "push" {
			return nil
		}
		more, _ := c.Push()
		return more
	})
}

func (c *Client) commitThen(message string, paths []string, then func(proto.Workspace) []proto.Command) ([]proto.Command, error) {
	if c.Current == nil {
		return nil, ErrNotReady
	}
	cmds, err := c.workspaceAction(proto.MethodCommit, proto.Commit{Reviewed: c.Workspace.reviewed(), Cwd: c.Current.Cwd, Message: message, Paths: paths, Partial: c.Workspace.Partial, Head: c.Workspace.Head}, locales.CommitFailed)
	if err == nil {
		c.Workspace.Committing = true
		session := c.Current.ID
		p := c.pending[cmds[0].ID]
		done := p.done
		p.done = func(raw json.RawMessage) []proto.Command {
			if c.Commits == nil {
				c.Commits = map[string]int{}
			}
			c.Commits[session]++
			next := done(raw)
			if c.Current == nil || c.Current.ID != session {
				return next
			}
			for _, path := range paths {
				if _, partial := c.Workspace.Partial[path]; partial {
					delete(c.Workspace.Partial, path)
					c.Workspace.Excluded[path] = true
				}
			}
			var committed proto.Workspace
			if json.Unmarshal(raw, &committed) != nil || committed.Head == "" {
				return next
			}
			return append(next, then(committed)...)
		}
	}
	return cmds, err
}

// Push pushes the current branch to origin.
func (c *Client) Push() ([]proto.Command, error) {
	if c.Current == nil {
		return nil, ErrNotReady
	}
	cmds, err := c.workspaceAction(proto.MethodPush, proto.WorkspaceQuery{Cwd: c.Current.Cwd}, locales.PushFailed)
	if err == nil {
		c.Workspace.Pushing = true
	}
	return cmds, err
}

// CreatePR pushes HEAD and opens a pull request.
func (c *Client) CreatePR(title, body string) ([]proto.Command, error) {
	return c.createPR(title, body, c.Workspace.Head, c.Workspace.Branch)
}

func (c *Client) createPR(title, body, head, branch string) ([]proto.Command, error) {
	if c.Current == nil {
		return nil, ErrNotReady
	}
	cmds, err := c.workspaceAction(proto.MethodCreatePR, proto.CreatePR{Head: head, Branch: branch, Cwd: c.Current.Cwd, Title: title, Body: body}, locales.PrFailed)
	if err == nil {
		c.Workspace.Pushing = true
	}
	return cmds, err
}

// Discard takes files of the current folder back to HEAD, by absolute
// path; none means every file not committed.
func (c *Client) Discard(paths []string) ([]proto.Command, error) {
	if c.Current == nil {
		return nil, ErrNotReady
	}
	// Never expand "all" on the host: new files may have appeared since review.
	if len(paths) == 0 {
		for _, f := range c.Workspace.Files {
			paths = append(paths, f.Path)
		}
		if len(paths) == 0 {
			return nil, ErrNotReady
		}
	}
	return c.workspaceAction(proto.MethodDiscard, proto.Discard{Reviewed: c.Workspace.reviewed(), Head: c.Workspace.Head, Cwd: c.Current.Cwd, Paths: paths}, locales.DiscardFailed)
}

// DraftMessage asks the model for a commit message for what the folder has not
// committed, or for a pull request's title and body.
func (c *Client) DraftMessage(pr bool) ([]proto.Command, error) {
	if !c.CanAct() || c.Workspace.Drafting {
		return nil, ErrNotReady
	}
	session, read := c.Current.ID, c.Workspace.Read
	c.Workspace.Message, c.Workspace.Body = "", ""
	c.Workspace.MessageRead, c.Workspace.Drafting = read, true
	here := func() bool {
		if sessionID(c.Current) != session {
			return false
		}
		c.Workspace.Drafting = false
		return true
	}
	cmd := c.read(proto.MethodCommitMessage, proto.CommitMessageQuery{SessionID: session, Cwd: c.Current.Cwd, PR: pr}, func(r json.RawMessage) []proto.Command {
		var m proto.CommitMessage
		if here() && json.Unmarshal(r, &m) == nil {
			// Read again since: the draft is still of these changes, about.
			c.Workspace.Message, c.Workspace.Body, c.Workspace.MessageRead = m.Message, m.Body, c.Workspace.Read
		}
		return nil
	})
	c.pending[cmd.ID].failed = func(e *proto.Error) []proto.Command {
		if here() {
			c.notice("fail", "%s", locales.DraftFailed(e.Message))
		}
		return nil
	}
	return []proto.Command{cmd}, nil
}

// Checkout switches the current folder's checked-out branch.
func (c *Client) Checkout(branch string) ([]proto.Command, error) {
	if c.Current == nil {
		return nil, ErrNotReady
	}
	return c.workspaceAction(proto.MethodCheckout, proto.Checkout{Cwd: c.Current.Cwd, Branch: branch}, locales.SwitchBranchFailed)
}

// keepWorkspace takes the answer to request id, unless a later request
// or another session has come since.
func (c *Client) keepWorkspace(id string) {
	session := c.Current.ID
	p := c.pending[id]
	startedWith, lastTest := c.Workspace.LastCheck, c.Workspace.Test
	keep := func(w proto.Workspace) {
		if c.Workspace.req == id && c.Current != nil && c.Current.ID == session {
			was := &c.Workspace
			was.Failed, was.Refreshing = "", false
			// Mutations return only Git state. A read started before a new test
			// must not bring the old receipt back over its result.
			if p.method != proto.MethodWorkspace || was.Testing || was.LastCheck != startedWith || was.Test != lastTest || w.Head == "" {
				w.LastCheck = was.LastCheck
			} else if w.LastCheck != nil && !w.LastCheck.ValidFor(session, c.Current.Cwd) {
				w.LastCheck = nil
			}
			if w.PR == nil && was.PR != nil && was.Branch == w.Branch {
				w.PR = was.PR // read on its own
			}
			c.Workspace.Workspace, c.Workspace.Committing, c.Workspace.Pushing = w, false, false
			c.Workspace.Diffs = map[string]proto.ChangeDiff{}
			c.Workspace.BaseDiffs = map[string]proto.ChangeDiff{}
			c.Workspace.Read++
		}
	}
	p.done = func(r json.RawMessage) []proto.Command {
		var w proto.Workspace
		if json.Unmarshal(r, &w) != nil {
			w = proto.Workspace{}
		}
		keep(w)
		return nil
	}
	p.failed = func(e *proto.Error) []proto.Command {
		if keep(proto.Workspace{}); c.Workspace.req == id {
			c.Workspace.Failed = e.Message
		}
		return nil
	}
	c.Workspace.req, c.Workspace.BranchStale, c.Workspace.Refreshing = id, false, true
}

// DiffUncommitted reads an uncommitted file as HEAD has it and as it is
// now into Workspace.Diffs.
func (c *Client) DiffUncommitted(path string) ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	session, req := c.Current.ID, c.Workspace.req
	return []proto.Command{c.read(proto.MethodWorkspaceDiff, proto.WorkspaceQuery{Cwd: c.Current.Cwd, Path: path}, func(r json.RawMessage) []proto.Command {
		var d proto.ChangeDiff
		if c.Current != nil && c.Current.ID == session && c.Workspace.req == req && c.Workspace.Diffs != nil && json.Unmarshal(r, &d) == nil {
			c.Workspace.Diffs[path] = d
		}
		return nil
	})}, nil
}

// DiffBase reads a file of the branch as its base has it and as it is
// now into Workspace.BaseDiffs.
func (c *Client) DiffBase(path string) ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	session, req := c.Current.ID, c.Workspace.req
	return []proto.Command{c.read(proto.MethodWorkspaceDiff, proto.WorkspaceQuery{Cwd: c.Current.Cwd, Path: path, Base: true}, func(r json.RawMessage) []proto.Command {
		var d proto.ChangeDiff
		if c.Current != nil && c.Current.ID == session && c.Workspace.req == req && c.Workspace.BaseDiffs != nil && json.Unmarshal(r, &d) == nil {
			c.Workspace.BaseDiffs[path] = d
		}
		return nil
	})}, nil
}

func (c *Client) TestRevision(head, command string) ([]proto.Command, error) {
	return c.testThen(head, command, func(proto.TestResult) []proto.Command { return nil })
}

// RevisionCheck returns the tested commit and whether the current worktree
// needs retesting. A commit test cannot cover partial or unstaged edits.
func (c *Client) RevisionCheck() (check *proto.RevisionCheck, stale bool) {
	w := &c.Workspace
	r := w.LastCheck
	if r == nil || w.Testing || c.Current == nil || !r.ValidFor(c.Current.ID, c.Current.Cwd) {
		return nil, false
	}
	return r, !c.CanAct() || c.Busy || w.Refreshing || w.BranchStale || w.Failed != "" ||
		w.Head != r.Head || w.Dirty || len(w.Files) > 0
}

// CanPublishChecked also requires the live command result. A restored
// receipt is for display and cannot re-enable an old publish action.
func (c *Client) CanPublishChecked(head string) bool {
	r, stale := c.RevisionCheck()
	t := c.Workspace.Test
	return !stale && r != nil && r.Head == head && r.Passed && t != nil && t.Head == head &&
		!t.Unconfirmed && t.Passed && r.Matches(t.Command)
}

func (c *Client) testThen(head, command string, then func(proto.TestResult) []proto.Command) ([]proto.Command, error) {
	if !c.CanAct() || head == "" || head != c.Workspace.Head || strings.TrimSpace(command) == "" || c.Workspace.Testing || c.Workspace.Committing {
		return nil, ErrNotReady
	}
	q := proto.CommitTest{Cwd: c.Current.Cwd, SessionID: c.Current.ID, Head: head, Command: command}
	if p := c.Plan; p != nil && !p.List && !c.Busy && !c.PlanPending && p.Complete() {
		q.PlanID = p.ID
	}
	cmd := c.read(proto.MethodTestCommit, q, nil)
	w := &c.Workspace
	w.Testing, w.testReq, w.Test, w.LastCheck = true, cmd.ID, nil, nil
	finish := func(result proto.TestResult) []proto.Command {
		if sessionID(c.Current) != q.SessionID || w.testReq != cmd.ID {
			return nil
		}
		w.Testing, w.testReq, w.BranchStale = false, "", true
		if c.Current.Cwd != q.Cwd {
			return nil
		}
		if !result.Unconfirmed {
			check := q.Check(result.Passed)
			w.LastCheck = &check
		}
		w.Test = &result
		return then(result)
	}
	p := c.pending[cmd.ID]
	p.done = func(raw json.RawMessage) []proto.Command {
		var result proto.TestResult
		// A missing verdict is not the same as a test reporting a failure.
		reply := struct {
			*proto.TestResult
			Passed *bool `json:"passed"`
		}{TestResult: &result}
		if json.Unmarshal(raw, &reply) != nil || reply.Passed == nil || result.Head != head || result.Command != command {
			return finish(proto.TestResult{Head: head, Command: command, Unconfirmed: true})
		}
		result.Passed = *reply.Passed && !result.Unconfirmed
		return finish(result)
	}
	p.failed = func(e *proto.Error) []proto.Command {
		return finish(proto.TestResult{Head: head, Command: command, Output: e.Message, Unconfirmed: true})
	}
	p.interrupted = func(error) { finish(proto.TestResult{Head: head, Command: command, Unconfirmed: true}) }
	return []proto.Command{cmd}, nil
}

func (c *Client) MergePR(p proto.MergePR) ([]proto.Command, error) {
	if !c.CanAct() || c.Workspace.Merging {
		return nil, ErrNotReady
	}
	p.SessionID = c.Current.ID
	p.Branch = c.Workspace.Branch
	c.Workspace.Merging = true
	cmd := c.mutate(proto.MethodMergePR, p, func(raw json.RawMessage) []proto.Command {
		var r proto.MergeResult
		if c.Current == nil || c.Current.ID != p.SessionID {
			return nil
		}
		c.Workspace.Merging = false
		if json.Unmarshal(raw, &r) != nil || r.Session.ID != p.SessionID {
			c.Workspace.BranchStale = true
			return nil
		}
		data, _ := json.Marshal(r.Session)
		c.sessionUpdated(proto.Event{Data: data})
		if pr := c.Workspace.PR; pr != nil && pr.URL == p.URL {
			pr.State = "merged"
		}
		if r.Warning != "" {
			c.notice("warn", "PR merged: %s", r.Warning)
		} else {
			c.notice("info", "PR merged")
		}
		return nil
	})
	c.pending[cmd.ID].failed = func(e *proto.Error) []proto.Command {
		if c.Current != nil && c.Current.ID == p.SessionID {
			c.Workspace.Merging = false
			c.notice("fail", "%s", e.Message)
		}
		return nil
	}
	return []proto.Command{cmd}, nil
}
