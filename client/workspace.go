package client

import (
	"encoding/json"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Workspace is what the current session's folder is in git, read on
// request: the app asks while BranchStale is set.
type Workspace struct {
	Merging  bool
	Test     *proto.TestResult
	Testing  bool
	Partial  map[string]proto.PartialFile
	Excluded map[string]bool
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
}

// ReadWorkspace reads the current session's folder again; only the
// latest request's answer is kept, and a failure leaves no branch.
func (c *Client) ReadWorkspace() ([]proto.Command, error) {
	return c.readWorkspace(false)
}

func (c *Client) LookupPR() ([]proto.Command, error) {
	return c.readWorkspace(true)
}

func (c *Client) readWorkspace(lookup bool) ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	cmd := c.read(proto.MethodWorkspace, proto.WorkspaceQuery{Cwd: c.Current.Cwd, LookupPR: lookup}, nil)
	c.keepWorkspace(cmd.ID)
	if lookup {
		// Asked for by hand: say so when there is nothing to show.
		session, p := c.Current.ID, c.pending[cmd.ID]
		keep := p.done
		p.done = func(raw json.RawMessage) []proto.Command {
			next := keep(raw)
			var w proto.Workspace
			if c.Current == nil || c.Current.ID != session || json.Unmarshal(raw, &w) != nil {
				return next
			}
			switch w.PRMissing {
			case "":
			case proto.PRNone:
				c.notice("", "%s", locales.PrNone())
			case proto.PRNoGH:
				c.notice("fail", "%s", locales.PrNoGH())
			default:
				c.notice("fail", "%s", locales.PrLookupFailed(w.PRMissing))
			}
			return next
		}
	}
	return []proto.Command{cmd}, nil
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

func (c *Client) CommitSelection(message, then string) ([]proto.Command, error) {
	paths := c.Workspace.SelectedPaths()
	if len(paths) == 0 || c.Workspace.Committing || c.Busy {
		return nil, ErrNotReady
	}
	return c.commit(message, paths, then)
}

func (c *Client) commit(message string, paths []string, then string) ([]proto.Command, error) {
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
			var more []proto.Command
			switch then {
			case "push":
				more, _ = c.Push()
			case "pr":
				var committed proto.Workspace
				if json.Unmarshal(raw, &committed) == nil && committed.Head != "" {
					more, _ = c.createPR(message, "", committed.Head, committed.Branch)
				}
			}
			return append(next, more...)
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

// DraftCommitMessage asks the model for a commit message for what the
// folder has not committed, into Workspace.Message.
func (c *Client) DraftCommitMessage() ([]proto.Command, error) {
	if !c.CanAct() {
		return nil, ErrNotReady
	}
	session, read := c.Current.ID, c.Workspace.Read
	c.Workspace.MessageRead = read
	return []proto.Command{c.read(proto.MethodCommitMessage, proto.CommitMessageQuery{SessionID: session, Cwd: c.Current.Cwd}, func(r json.RawMessage) []proto.Command {
		var m proto.CommitMessage
		if json.Unmarshal(r, &m) == nil && c.Current != nil && c.Current.ID == session && c.Workspace.Read == read {
			c.Workspace.Message = m.Message
		}
		return nil
	})}, nil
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
	keep := func(w proto.Workspace) {
		if c.Workspace.req == id && c.Current != nil && c.Current.ID == session {
			c.Workspace.Failed = ""
			c.Workspace.Workspace, c.Workspace.Committing, c.Workspace.Pushing = w, false, false
			c.Workspace.Diffs = map[string]proto.ChangeDiff{}
			c.Workspace.BaseDiffs = map[string]proto.ChangeDiff{}
			c.Workspace.Read++
		}
	}
	p := c.pending[id]
	p.done = func(r json.RawMessage) []proto.Command {
		var w proto.Workspace
		_ = json.Unmarshal(r, &w)
		keep(w)
		return nil
	}
	p.failed = func(e *proto.Error) []proto.Command {
		if keep(proto.Workspace{}); c.Workspace.req == id {
			c.Workspace.Failed = e.Message
		}
		return nil
	}
	c.Workspace.req, c.Workspace.BranchStale = id, false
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
	if !c.CanAct() || head == "" || head != c.Workspace.Head || c.Workspace.Testing || c.Workspace.Committing {
		return nil, ErrNotReady
	}
	id := c.Current.ID
	c.Workspace.Testing = true
	c.Workspace.Test = nil
	finish := func(result proto.TestResult) []proto.Command {
		if sessionID(c.Current) == id {
			c.Workspace.Testing = false
			c.Workspace.Test = &result
			c.Workspace.BranchStale = true
		}
		return nil
	}
	q := proto.CommitTest{Cwd: c.Current.Cwd, Head: head, Command: command}
	cmd := c.read(proto.MethodTestCommit, q, func(raw json.RawMessage) []proto.Command {
		var result proto.TestResult
		_ = json.Unmarshal(raw, &result)
		return finish(result)
	})
	c.pending[cmd.ID].failed = func(e *proto.Error) []proto.Command {
		return finish(proto.TestResult{Head: head, Command: command, Output: e.Message})
	}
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
			c.notice("warn", "PR merged · %s", r.Warning)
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
