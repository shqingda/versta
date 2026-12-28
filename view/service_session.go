package view

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// 会话本身：新建、打开、整理、分叉和回退。

// NewSession opens the composer in the last active project unless explicitly targeted.
func (v *Versta) NewSession(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.newChat(cwd, nil) })
}

func (s *Store) recentProject() string {
	if s.filter != "" && !s.folderOmitted(s.filter) {
		return s.filter
	}
	var latest *proto.Session
	for i := range s.c.Sessions {
		x := &s.c.Sessions[i]
		dir := projectDir(*x)
		if x.Archived || x.Empty || dir == "" || isNoProject(dir) || s.folderOmitted(dir) || s.projectHidden(dir) {
			continue
		}
		if latest == nil || x.Updated.After(latest.Updated) {
			latest = x
		}
	}
	if latest != nil {
		return projectDir(*latest)
	}
	if s.c.Cwd != "" && !isNoProject(s.c.Cwd) && !s.folderOmitted(s.c.Cwd) && !s.projectHidden(s.c.Cwd) {
		return s.c.Cwd
	}
	for _, x := range s.c.Sessions {
		if dir := projectDir(x); !x.Archived && dir != "" && !isNoProject(dir) && !s.folderOmitted(dir) && !s.projectHidden(dir) {
			return dir
		}
	}
	return noProjectSentinel
}

// A nil pick uses the default agent. One without an agent selects Ogma.
func (s *Store) newChat(cwd string, pick *proto.SessionCreate) ([]proto.Command, error) {
	s.page = PageSession
	var shown []proto.Command
	if cwd != "" && s.c.Phase == client.Ready { // a session in a removed project brings it back
		var err error
		if shown, err = s.showProject(cwd); err != nil {
			return nil, err
		}
	}
	cmds, err := s.openNew(cwd, pick)
	return append(shown, cmds...), err
}

func (s *Store) openNew(cwd string, pick *proto.SessionCreate) ([]proto.Command, error) {
	if cwd == "" {
		cwd = s.recentProject()
	}
	if cwd == noProjectSentinel {
		dir, err := noProjectDir()
		if err != nil {
			return nil, err
		}
		cwd = dir
	}
	if s.filter != cwd {
		s.filter = ""
	}
	c := s.c
	if s.fresh() && c.Current.Empty && c.Current.Cwd == cwd && (pick == nil || pick.Engine == c.Current.Engine) {
		return nil, nil
	}
	if pick != nil {
		if c.Phase != client.Ready {
			return nil, client.ErrNotReady
		}
		c.Cwd = cwd
		return c.NewWith(*pick)
	}
	return c.NewSessionIn(cwd)
}

const noProjectSentinel = "__no_project__"

func noProjectPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".versta", "scratch")
}

func isNoProject(cwd string) bool {
	p := noProjectPath()
	return p != "" && cwd != "" && filepath.Clean(cwd) == filepath.Clean(p)
}

func noProjectDir() (string, error) {
	dir := noProjectPath()
	if dir == "" {
		return "", os.ErrNotExist
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return dir, nil
}

// ChooseFolder asks the user for a folder and starts a session there. It
// returns false when the user canceled.
func (v *Versta) ChooseFolder(ctx context.Context) (bool, error) {
	if v.s.host == nil {
		return false, nil
	}
	dir, err := v.s.host.ChooseFolder(ctx)
	if err != nil || dir == "" {
		return false, err
	}
	return true, v.NewSession(dir)
}

// OpenSession shows the session id.
func (v *Versta) OpenSession(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.page = PageSession
		v.s.prefs = prefs{} // a notification opens one under the settings
		return v.s.c.Open(id)
	})
}

// LoadOlder loads the open session's earlier messages.
func (v *Versta) LoadOlder() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.LoadOlder() })
}

// Rename gives the session id a title.
func (v *Versta) Rename(id, title string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Rename(id, strings.TrimSpace(title)) })
}

// Pin pins or unpins the session id.
func (v *Versta) Pin(id string, pinned bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		return v.s.c.Flag(proto.SessionFlag{SessionID: id, Pinned: &pinned})
	})
}

// Archive archives or unarchives the session id.
func (v *Versta) Archive(id string, archived bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		return v.s.archive(id, archived)
	})
}

// MarkUnread marks the session id unread, or read.
func (v *Versta) MarkUnread(id string, unread bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		if !unread {
			return v.s.c.Seen(id), nil
		}
		mark := "unread"
		return v.s.c.Flag(proto.SessionFlag{SessionID: id, Mark: &mark})
	})
}

// Fork starts a session that goes on from the session id.
func (v *Versta) Fork(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Fork(id) })
}

// Delete deletes the session id.
func (v *Versta) Delete(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		cmds, err := v.s.c.Delete(id)
		if err == nil {
			v.s.sessionGone(id, false)
		}
		return cmds, err
	})
}

// FilterProject shows the sessions of the folder cwd in the sidebar, or
// all of them for "".
func (v *Versta) FilterProject(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.filter = cwd
		return v.s.showProject(cwd)
	})
}

// ShowArchived lists archived sessions in the sidebar too.
func (v *Versta) ShowArchived(show bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.showArchived = show
		return nil, nil
	})
}

// Retitle asks the model for a new title for the session id.
func (v *Versta) Retitle(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Retitle(id) })
}

// PickFolder asks the user for a folder and returns it, "" when canceled.
func (v *Versta) PickFolder(ctx context.Context) (string, error) {
	if v.s.host == nil {
		return "", nil
	}
	return v.s.host.ChooseFolder(ctx)
}

// StartWith begins the open session, while it has nothing in it, the way
// its start id says.
func (v *Versta) StartWith(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.startWith(id) })
}

// MoveNewSession moves the open session, while it has nothing in it, to
// the folder cwd; otherwise it starts a session there.
func (v *Versta) MoveNewSession(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.page = PageSession
		if cwd == "" || cwd == noProjectSentinel {
			dir, err := noProjectDir()
			if err != nil {
				return nil, err
			}
			cwd = dir
		}
		if v.s.filter != cwd {
			v.s.filter = ""
		}
		restore, err := v.s.setFolderOmitted(cwd, false)
		if err != nil {
			return nil, err
		}
		shown, err := v.s.showProject(cwd)
		if err != nil {
			return nil, err
		}
		restore = append(restore, shown...)
		if v.s.fresh() && projectDir(*v.s.c.Current) == cwd {
			return restore, nil
		}
		cmds, err := v.s.moveFresh(cwd)
		return append(restore, cmds...), err
	})
}

// SetWorktree makes the open session, before its first message, work in
// a git worktree of its own, or in its folder.
func (v *Versta) SetWorktree(on bool) error {
	return v.update(proto.SessionUpdate{Worktree: &on})
}

// Checkout switches the open session's folder to branch.
func (v *Versta) Checkout(branch string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if c := v.s.c; v.s.fresh() && c.Current.Worktree {
			return c.Update(proto.SessionUpdate{WorktreeBase: &branch})
		}
		return v.s.c.Checkout(branch)
	})
}

// ToolOutput returns the original text when the view only carries a preview.
func (v *Versta) ToolOutput(session string, key int) (string, error) {
	var out string
	v.s.call(func() {
		if session != v.s.currentID() {
			return
		}
		for _, e := range v.s.c.Entries {
			if e.Key == key && e.Role == client.Tool {
				if isTerminalTool(e.Text) {
					out = terminalText(e.Output)
				} else {
					out = e.Output
				}
				return
			}
		}
	})
	if out == "" {
		return "", errNoRequest
	}
	return out, nil
}

// SessionMarkdown is the open session as Markdown, for the clipboard.
func (v *Versta) SessionMarkdown() string {
	var md string
	v.s.call(func() { md = v.s.sessionMarkdown() })
	return host.RedactSecrets(md)
}

// OpenInEditor opens the open session's folder in the preferred editor.
func (v *Versta) OpenInEditor() error {
	var dir string
	v.s.call(func() {
		if c := v.s.c.Current; c != nil {
			dir = c.Cwd
		}
	})
	return openFolder(dir)
}

// RewindTurn shows the choices for seq, or the latest prompt for zero.
func (v *Versta) RewindTurn(seq int64) error {
	return v.s.act(func() ([]proto.Command, error) { return nil, v.s.showRewind(seq) })
}

// RetryTurn takes the session back to before the turn seq, its files too
// when it or a later turn changed any, and sends its prompt again.
func (v *Versta) RetryTurn(sessionID string, seq int64) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		if seq <= 0 || !slices.ContainsFunc(v.s.c.Turns, func(turn client.Turn) bool { return turn.Seq == seq }) {
			return nil, errNoRequest
		}
		c := v.s.c
		if c.Busy {
			return nil, client.ErrNotReady
		}
		action := "conversation"
		for _, t := range c.Changes.Turns {
			if t.TurnSeq >= seq && len(t.Files) > 0 && !c.Changes.Reverted[t.TurnSeq] {
				action = "both"
				break
			}
		}
		return c.Retry(seq, action)
	})
}

// DropFolder starts a session in the first folder of paths, which the
// window got dropped on it, when there is no project yet; it says whether
// it did.
func (v *Versta) DropFolder(paths []string) (bool, error) {
	var cwd string
	v.s.call(func() { cwd, v.s.dropped, v.s.droppedAt = v.s.c.Cwd, paths, time.Now() })
	if cwd != "" && !isNoProject(cwd) {
		return false, nil
	}
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return true, v.NewSession(p)
		}
	}
	return false, nil
}

func (v *Versta) WorktreeAction(action, target string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		return v.s.c.WorktreeAction(action, target)
	})
}

// SaveMarkdown exports the open session's Markdown into a user-chosen folder.
func (v *Versta) SaveMarkdown(ctx context.Context) (string, error) {
	if v.s.host == nil {
		return "", errNoRequest
	}
	var md, title string
	v.s.call(func() {
		md = v.s.sessionMarkdown()
		if v.s.c.Current != nil {
			title = sessionTitle(*v.s.c.Current)
		}
	})
	dir, err := v.s.host.ChooseFolder(ctx)
	if err != nil || dir == "" {
		return "", err
	}
	name := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == ':' || r < 32 {
			return '-'
		}
		return r
	}, strings.TrimSpace(title))
	if name == "" {
		name = "session"
	}
	path := filepath.Join(dir, name+".md")
	if err := os.WriteFile(path, []byte(md), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func (s *Store) folderOmitted(cwd string) bool {
	return s.c.Settings != nil && slices.Contains(s.c.Settings.OmittedFolders, cwd)
}

func (s *Store) setFolderOmitted(cwd string, omit bool) ([]proto.Command, error) {
	if s.folderOmitted(cwd) == omit {
		return nil, nil
	}
	if s.c.Settings == nil || cwd == "" || isNoProject(cwd) {
		return nil, errNoRequest
	}
	set := *s.c.Settings
	dirs := slices.Clone(set.OmittedFolders)
	if omit {
		dirs = append(dirs, cwd)
	} else {
		dirs = slices.DeleteFunc(dirs, func(dir string) bool { return dir == cwd })
	}
	set.OmittedFolders = dirs
	return s.c.SaveSettings(set)
}

// OmitFolder removes a folder only from the new chat picker.
func (v *Versta) OmitFolder(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) {
		s := v.s
		active := s.fresh() && projectDir(*s.c.Current) == cwd
		var dir string
		if active {
			var err error
			dir, err = noProjectDir()
			if err != nil {
				return nil, err
			}
		}
		cmds, err := s.setFolderOmitted(cwd, true)
		if err != nil || !active {
			return cmds, err
		}
		next, err := s.newChat(dir, nil)
		s.movingFresh = err == nil
		return append(cmds, next...), err
	})
}
