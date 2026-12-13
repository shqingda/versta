package view

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/shqingda/versta/client"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// Versta is what the page may ask of the app: each method is something the
// user did. The page learns what came of it from the patches, not from the
// method's result.
type Versta struct {
	s *Store
}

// NewService returns the service of a store, for the page to call.
func NewService(s *Store) *Versta { return &Versta{s: s} }

// Snapshot returns the whole view; the patches that follow it have greater
// revisions.
func (v *Versta) Snapshot() View { return v.s.Snapshot() }

// NewSession starts a session in the folder cwd, or the app's folder when
// cwd is empty, and opens it.
func (v *Versta) NewSession(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.page = PageSession
		if cwd == "" {
			return v.s.c.NewSession()
		}
		return v.s.c.NewSessionIn(cwd)
	})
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
		return v.s.c.Open(id)
	})
}

// Prompt sends text to the open session. It returns once the kernel has
// it: the turn runs on, and its progress arrives as patches.
func (v *Versta) Prompt(sessionID, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.Prompt(text)
	})
}

// Cancel stops the open session's turn.
func (v *Versta) Cancel(sessionID string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.Cancel()
	})
}

// asks reports whether a permission request id is waiting.
func (s *Store) asks(id string) bool {
	for _, ap := range s.c.Approvals {
		if ap.ID == id && ap.Kind != "question" {
			return true
		}
	}
	return false
}

// isCurrent checks that an action on sessionID applies to the open session.
func (s *Store) isCurrent(sessionID string) error {
	if s.c.Current == nil || s.c.Current.ID != sessionID {
		return errNoSession
	}
	return nil
}

// Submit sends what the composer holds to the session sessionID, as what
// it means now: the answer to the model's question, words declining the
// step waiting for approval, a / command, a ! shell command, or a prompt,
// queued while a turn runs.
func (v *Versta) Submit(sessionID, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.submit(text)
	})
}

// Steer sends text the other way than Submit does while a turn runs: into
// the turn, after its current tool calls, or, when the user has Return do
// that, queued for the next.
func (v *Versta) Steer(sessionID, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.sendPrompt(strings.TrimSpace(text), v.s.c.Can(proto.CanSteer) && !v.s.enterSteers())
	})
}

// DismissSide puts the answer to a question asked aside away.
func (v *Versta) DismissSide() error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.c.ClearSide()
		return nil, nil
	})
}

// SetPlan has the open session read and plan only, or work again.
func (v *Versta) SetPlan(on bool) error {
	agent := ""
	if on {
		agent = proto.AgentPlan
	}
	return v.update(proto.SessionUpdate{Agent: &agent})
}

// AttachFiles asks the user for files. Images wait to go with the next
// prompt; of the others it returns the paths, for the prompt to mention.
func (v *Versta) AttachFiles(ctx context.Context) ([]string, error) {
	if v.s.host == nil {
		return []string{}, nil
	}
	paths, err := v.s.host.ChooseFiles(ctx)
	if err != nil {
		return []string{}, err
	}
	return v.attachPaths(paths)
}

// AttachImage attaches an image pasted or dropped into the page, as base64.
func (v *Versta) AttachImage(name, data string) error {
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return err
	}
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		images, err := addImage(v.s.c.DraftImages, name, b)
		if err != nil {
			return nil, err
		}
		return v.s.c.SetDraftImages(images)
	})
}

// Detach takes an attachment back.
func (v *Versta) Detach(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		images := v.s.c.DraftImages
		i := slices.IndexFunc(images, func(a proto.Image) bool { return a.ID == id })
		if i < 0 {
			return nil, nil
		}
		return v.s.c.SetDraftImages(slices.Delete(slices.Clone(images), i, i+1))
	})
}

// RunCommand carries out the / command name of the open session with
// args, the text after it.
func (v *Versta) RunCommand(sessionID, name, args string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if name != "new" {
			if err := v.s.isCurrent(sessionID); err != nil {
				return nil, err
			}
		}
		return v.s.runCommand(name, args)
	})
}

// RespondPermission answers the permission request requestID with the
// option optionID. command, for an editable command, is the command line
// as the user changed it, to run in its place; reason is why the user
// rejected it.
func (v *Versta) RespondPermission(requestID, optionID, command, reason string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if !v.s.asks(requestID) {
			return nil, errNoRequest
		}
		ans, ok := answer(requestID, optionID, command, reason)
		if !ok {
			return nil, errNoRequest
		}
		return v.s.c.Respond(ans)
	})
}

// AnswerQuestion answers the question requestID with the choice optionID,
// or with text when optionID is empty; both empty skip the question.
func (v *Versta) AnswerQuestion(requestID, optionID, text string) error {
	return v.s.act(func() ([]proto.Command, error) {
		for _, ap := range v.s.c.Approvals {
			if ap.ID != requestID || ap.Kind != "question" {
				continue
			}
			if optionID != "" {
				i, err := strconv.Atoi(optionID)
				if err != nil || i < 0 || i >= len(ap.Options) {
					return nil, errNoRequest
				}
				text = ap.Options[i]
			}
			return v.s.c.Reply(requestID, text)
		}
		return nil, errNoRequest
	})
}

// SetDraft keeps what is being written to the session sessionID, so that
// it is there when the session opens again.
func (v *Versta) SetDraft(sessionID, text string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.SetDraft(sessionID, text) })
}

// Unqueue takes back a prompt waiting for the turn to end.
func (v *Versta) Unqueue(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Unqueue(id) })
}

// SendNow sends a queued prompt into the running turn.
func (v *Versta) SendNow(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.SendNow(id) })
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
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Delete(id) })
}

// SetModel, SetEffort and SetMode change the open session's settings.
func (v *Versta) SetModel(model string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		u := proto.SessionUpdate{Model: &model}
		if v.s.c.Current.Account == "" {
			if acc := v.s.account(); acc != "" {
				u.Account = &acc
			}
		}
		return v.s.c.Update(u)
	})
}

// SearchFiles returns up to 20 relative file paths in the open session's
// folder matching query (case-insensitive substring) for @ mentions.
func (v *Versta) SearchFiles(query string) []string {
	var cwd string
	v.s.call(func() {
		if v.s.c.Current != nil && v.s.c.Current.Cwd != "" {
			cwd = v.s.c.Current.Cwd
		} else {
			cwd = v.s.c.Cwd
		}
	})
	if cwd == "" {
		return []string{}
	}
	return searchProjectFiles(cwd, query, 20)
}

func (v *Versta) SetEffort(effort string) error {
	return v.update(proto.SessionUpdate{Effort: &effort})
}

func (v *Versta) SetMode(mode string) error {
	return v.update(proto.SessionUpdate{Mode: &mode})
}

func (v *Versta) update(u proto.SessionUpdate) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		return v.s.c.Update(u)
	})
}

// RevertTurn undoes what the turn seq changed, or redoes it; path limits
// it to one file.
func (v *Versta) RevertTurn(seq int64, path string, redo bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Revert(seq, path, redo) })
}

// FilterProject shows the sessions of the folder cwd in the sidebar, or
// all of them for "".
func (v *Versta) FilterProject(cwd string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.filter = cwd
		if set := v.s.c.Settings; set != nil && slices.Contains(set.HiddenProjects, cwd) {
			return v.s.hideProject(cwd, false)
		}
		return nil, nil
	})
}

// ShowArchived lists archived sessions in the sidebar too.
func (v *Versta) ShowArchived(show bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.showArchived = show
		return nil, nil
	})
}

// ShowInspector opens the inspector beside the session on scope
// ("session" or "uncommitted"; "" for uncommitted in a git folder, else
// session), or shuts it.
func (v *Versta) ShowInspector(open bool, scope string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.showInspector(open, scope) })
}

func (v *Versta) MaximizeInspector(full bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.maximized = full && v.s.insp.open
		return nil, nil
	})
}

// RevertFile takes back what the turn seq did to the file path (absolute),
// or puts it back with redo.
func (v *Versta) RevertFile(seq int64, path string, redo bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Revert(seq, path, redo) })
}

// RevertAll takes back every change of the session's turns not yet taken
// back, the latest first.
func (v *Versta) RevertAll() error {
	return v.s.act(func() ([]proto.Command, error) {
		c := v.s.c
		var out []proto.Command
		for i := len(c.Changes.Turns) - 1; i >= 0; i-- {
			t := c.Changes.Turns[i]
			if v.s.insp.scope == ScopeTurn && t.TurnSeq != v.s.lastTurn() {
				continue
			}
			if len(t.Files) == 0 || c.Changes.Reverted[t.TurnSeq] {
				continue
			}
			cmds, err := c.Revert(t.TurnSeq, "", false)
			if err != nil {
				return out, err
			}
			out = append(out, cmds...)
		}
		return out, nil
	})
}

// Commit commits the selected changes with message; push
// then pushes the branch.
func (v *Versta) Commit(message string, push bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		message = strings.TrimSpace(message)
		if message == "" {
			return nil, errorString(locales.CommitMessageRequired())
		}
		next := ""
		if push {
			next = "push"
		}
		return v.s.c.CommitSelection(message, next)
	})
}

// Push pushes the session's branch.
func (v *Versta) Push() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Push() })
}

// Retitle asks the model for a new title for the session id.
func (v *Versta) Retitle(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Retitle(id) })
}

// ShowPalette opens ⌘K, or shuts it.
func (v *Versta) ShowPalette(open bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.pal = palette{open: open}
		return nil, nil
	})
}

// SearchPalette shows what matches query in ⌘K: sessions and commands by
// name, and messages by content.
func (v *Versta) SearchPalette(query string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if !v.s.pal.open {
			return nil, nil
		}
		v.s.pal.query = query
		if v.s.pal.list == "findfile" && v.s.c.Current != nil {
			cwd := v.s.c.Current.Cwd
			v.s.pal.files = nil
			go func() {
				files := searchProjectFiles(cwd, query, 20)
				v.s.call(func() {
					if v.s.pal.list == "findfile" && v.s.pal.query == query && v.s.c.Current != nil && v.s.c.Current.Cwd == cwd {
						v.s.pal.files = files
						v.s.dirty = true
					}
				})
			}()
			return nil, nil
		}
		if v.s.pal.list != "" {
			return nil, nil
		}
		return v.s.c.Search(strings.TrimSpace(query)), nil
	})
}

// RunPalette carries out the row id of ⌘K and shuts it.
func (v *Versta) RunPalette(ctx context.Context, id string) error {
	if id == "c:backup" || id == "c:restore" {
		h, ok := v.s.host.(interface {
			BackupPath(context.Context, bool) (string, error)
		})
		if !ok {
			return errNoRequest
		}
		save := id == "c:backup"
		var p proto.BackupFile
		if err := v.s.act(func() ([]proto.Command, error) {
			if v.s.c.Current == nil {
				return nil, errNoSession
			}
			p.Cwd = v.s.c.Current.Cwd
			if save {
				p.SessionID = v.s.currentID()
			}
			v.s.pal = palette{}
			return nil, nil
		}); err != nil {
			return err
		}
		path, err := h.BackupPath(ctx, save)
		if err != nil || path == "" {
			return err
		}
		p.Path = path
		return v.s.act(func() ([]proto.Command, error) { return v.s.c.BackupFile(p), nil })
	}
	if pane, ok := strings.CutPrefix(id, "c:settings/"); ok {
		return v.openSettingsPane(pane)
	}
	if id == "c:editor" || id == "c:updates" {
		if err := v.ShowPalette(false); err != nil {
			return err
		}
		if id == "c:editor" {
			return v.OpenInEditor()
		}
		if h, ok := v.s.host.(updateChecker); ok {
			h.CheckForUpdates()
			return nil
		}
		return errNoRequest
	}
	return v.s.act(func() ([]proto.Command, error) { return v.s.runPalette(id) })
}

// ShowAutomations shows the scheduled tasks page in place of the session,
// or goes back to the session.
func (v *Versta) ShowAutomations(open bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.page = PageSession
		if !open {
			return nil, nil
		}
		v.s.page = PageAutomations
		return v.s.c.ReadAutomations()
	})
}

// AutomationForm is the sheet for the scheduled task id, or for a new one
// when id is empty.
func (v *Versta) AutomationForm(id string) AutomationForm {
	var f AutomationForm
	v.s.call(func() { f = v.s.automationForm(id) })
	return f
}

// NextRun tells when the trigger would next run, or why it cannot.
func (v *Versta) NextRun(t Trigger) (string, error) {
	var (
		out string
		err error
	)
	v.s.call(func() { out, err = v.s.nextRun(t) })
	return out, err
}

// SaveAutomation makes the scheduled task of the sheet, or changes it.
func (v *Versta) SaveAutomation(f AutomationForm) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveAutomation(f) })
}

// EnableAutomation turns the scheduled task id on or off.
func (v *Versta) EnableAutomation(id string, on bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		a := v.s.automation(id)
		if a == nil {
			return nil, errNoRequest
		}
		b := *a
		b.Enabled = on
		return v.s.c.UpsertAutomation(b)
	})
}

// DuplicateAutomation makes a copy of the scheduled task id, turned off.
func (v *Versta) DuplicateAutomation(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		a := v.s.automation(id)
		if a == nil {
			return nil, errNoRequest
		}
		return v.s.c.UpsertAutomation(proto.Automation{Name: a.Name + " 2", Prompt: a.Prompt, Cwd: a.Cwd, Schedule: a.Schedule, Mode: a.Mode})
	})
}

// RunAutomation runs the scheduled task id now.
func (v *Versta) RunAutomation(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RunAutomation(id) })
}

// DeleteAutomation deletes the scheduled task id.
func (v *Versta) DeleteAutomation(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.DeleteAutomation(id) })
}

// PickFolder asks the user for a folder and returns it, "" when canceled.
func (v *Versta) PickFolder(ctx context.Context) (string, error) {
	if v.s.host == nil {
		return "", nil
	}
	return v.s.host.ChooseFolder(ctx)
}

// OpenSettings shows the settings window and reads what it shows.
func (v *Versta) OpenSettings() error {
	return v.openSettingsPane("accounts")
}

func (v *Versta) openSettingsPane(pane string) error {
	err := v.s.act(func() ([]proto.Command, error) {
		v.s.pal = palette{}
		n := v.s.prefs.navigation + 1
		cmds, err := v.s.showSettings(true)
		v.s.prefs.pane, v.s.prefs.navigation = pane, n
		return cmds, err
	})
	if v.s.host != nil {
		v.s.host.OpenSettings(func() { v.s.act(func() ([]proto.Command, error) { return v.s.showSettings(false) }) })
	}
	return err
}

// UpdateSettings changes the settings of new sessions.
func (v *Versta) UpdateSettings(p SettingsPatch) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.updateSettings(p) })
}

// SignOut signs the account id out.
func (v *Versta) SignOut(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Logout(id) })
}

// TrustMCP lets the project's MCP server name run, or stops it.
func (v *Versta) TrustMCP(name string, trust bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.TrustMCP(name, trust) })
}

// RemoveMCP removes the MCP server name, the project's or the user's.
func (v *Versta) RemoveMCP(name string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RemoveMCP(name, project) })
}

// ToggleSkill turns the skill name on or off.
func (v *Versta) ToggleSkill(name string, enabled bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.ToggleSkill(name, enabled) })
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
		return v.s.moveFresh(cwd)
	})
}

// SetWorktree makes the open session, before its first message, work in
// a git worktree of its own, or in its folder.
func (v *Versta) SetWorktree(on bool) error {
	return v.update(proto.SessionUpdate{Worktree: &on})
}

// Checkout switches the open session's folder to branch.
func (v *Versta) Checkout(branch string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Checkout(branch) })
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
				out = e.Output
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
	return md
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
func (v *Versta) RetryTurn(seq int64) error {
	return v.s.act(func() ([]proto.Command, error) {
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

// Login adds an account from provider: with key when it is not "", else
// by its sign-in method, device asking for a code to enter elsewhere. It
// returns once the sign-in has begun; the settings' SignIn follows it.
func (v *Versta) Login(provider, method, key string, device bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.login(provider, method, key, device) })
}

// CancelLogin gives up the sign-in under way.
func (v *Versta) CancelLogin() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.CancelLogin() })
}

// OpenLink opens a web address in the default browser: where an API key is
// made, or a sign-in page to open again.
func (v *Versta) OpenLink(url string) error { return openLink(url) }

// ChooseDownloads asks for the folder the browser saves files to.
func (v *Versta) ChooseDownloads(ctx context.Context) error {
	if v.s.host == nil {
		return nil
	}
	dir, err := v.s.host.ChooseFolder(ctx)
	if err != nil || dir == "" {
		return err
	}
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveBrowsing(&dir, false) })
}

// DownloadPath is where a download named name goes: the chosen folder,
// numbered when a file has that name. The app's download listener asks it.
func (v *Versta) DownloadPath(name string) string {
	var dir string
	v.s.call(func() {
		if set := v.s.c.Settings; set != nil {
			dir = set.BrowserDownloads
		}
	})
	return freePath(downloadsDir(dir), name)
}

// ReadDiff reads the change of the inspector's file id, as it comes into sight.
func (v *Versta) ReadDiff(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.readDiff(id) })
}

// ClearBrowsing deletes what sites stored in the browser and closes its tabs.
func (v *Versta) ClearBrowsing() error {
	b, ok := v.s.host.(Browsing)
	if !ok {
		return errors.New("this app keeps no browser data")
	}
	if err := b.ClearBrowsingData(); err != nil {
		return err
	}
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveBrowsing(nil, true) })
}

// BrowserMenu shows the browser's menu at a place in the window, in fractions
// of its size, and does what is picked.
func (v *Versta) BrowserMenu(ctx context.Context, x, y float64) error {
	b, ok := v.s.host.(Browsing)
	if !ok {
		return errNoRequest
	}
	switch pick, err := b.BrowserMenu(ctx, x, y); {
	case err != nil:
		return err
	case pick == "settings":
		return v.openSettingsPane("browser")
	case pick == "clear":
		return v.ClearBrowsing()
	}
	return nil
}

// AddMCP adds an MCP server: target is an http(s) address, or a command
// and its arguments.
func (v *Versta) AddMCP(name, target string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.addMCP(name, target, project) })
}

// SaveHook adds a hook (id "") or changes the one id names; an empty
// command removes it.
func (v *Versta) SaveHook(id, event, matcher, command string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveHook(id, event, matcher, command, project) })
}

// InstallPlugin installs a plugin from source: a folder, a git address or
// a GitHub owner/name.
func (v *Versta) InstallPlugin(source string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.InstallPlugin(strings.TrimSpace(source), project) })
}

// TogglePlugin turns a plugin on or off.
func (v *Versta) TogglePlugin(name string, enabled bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.TogglePlugin(name, enabled) })
}

// RemovePlugin uninstalls a plugin.
func (v *Versta) RemovePlugin(name string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RemovePlugin(name) })
}

// ShowInspectorTab puts the inspector's tab ("changes", "files",
// "terminal" or "browser") in front, opening the inspector.
func (v *Versta) ShowInspectorTab(tab string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.showTab(tab) })
}

// OpenTreeFolder opens or shuts a folder of the files tab (relative to the
// session's folder).
func (v *Versta) OpenTreeFolder(path string, open bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.files = nil
		return nil, v.s.openTreeFolder(path, open)
	})
}

// PickFile shows a file of the files tab; "" shows none.
func (v *Versta) PickFile(path string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.files = nil
		return nil, v.s.pickFile(path)
	})
}

// ReloadFiles reads the files tab again.
func (v *Versta) ReloadFiles() error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.insp.files = nil
		return nil, nil
	})
}

// RunShell runs a command in the open session's folder, as !command does.
func (v *Versta) RunShell(sessionID, command string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.Shell(strings.TrimSpace(command))
	})
}

// Browse changes the inspector's browser: "go" loads address in the tab
// in front, "new" opens a tab, "close" and "select" act on tab i.
func (v *Versta) Browse(op string, i int, address string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.browse(op, i, address) })
}

// OpenFileInEditor opens a file of the session's folder (relative to it)
// in the editor the toolbar offers.
func (v *Versta) OpenFileInEditor(path string) error {
	rel, ok := inside(path)
	if !ok {
		return errNoRequest
	}
	var dir string
	v.s.call(func() {
		if c := v.s.c.Current; c != nil {
			dir = c.Cwd
		}
	})
	if dir == "" {
		return errNoRequest
	}
	return openFolder(filepath.Join(dir, rel))
}

// DropFolder starts a session in the first folder of paths, which the
// window got dropped on it, when there is no project yet; it says whether
// it did.
func (v *Versta) DropFolder(paths []string) (bool, error) {
	var cwd string
	v.s.call(func() { cwd = v.s.c.Cwd })
	if cwd != "" {
		return false, nil
	}
	for _, p := range paths {
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			return true, v.NewSession(p)
		}
	}
	return false, nil
}

// Discard takes a file of the session's folder (absolute) back to its last
// commit, deleting it if the commit lacks it; "" takes every file.
func (v *Versta) Discard(path string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoRequest
		}
		var paths []string
		if path != "" {
			paths = []string{path}
		}
		return v.s.c.Discard(paths)
	})
}

// CommitAndPR commits the selection with message and opens a pull request
// titled with it.
func (v *Versta) CommitAndPR(message string) error {
	return v.s.act(func() ([]proto.Command, error) {
		message = strings.TrimSpace(message)
		if message == "" {
			return nil, errorString(locales.CommitMessageRequired())
		}
		return v.s.c.CommitSelection(message, "pr")
	})
}

// RetryMCP connects to an MCP server that failed again.
func (v *Versta) RetryMCP(name string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RetryMCP(name) })
}

// LoginMCP signs in to a remote MCP server in the browser.
func (v *Versta) LoginMCP(name string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.LoginMCP(name) })
}

func (v *Versta) SelectCommitFile(path string, selected bool) error {
	return v.s.act(func() ([]proto.Command, error) {
		w := &v.s.c.Workspace
		if w.Committing || !slices.ContainsFunc(w.Files, func(f proto.ChangeFile) bool { return f.Path == path }) {
			return nil, errNoRequest
		}
		if w.Excluded == nil {
			w.Excluded = map[string]bool{}
		}
		delete(w.Partial, path)
		if selected {
			delete(w.Excluded, path)
		} else {
			w.Excluded[path] = true
		}
		return nil, nil
	})
}

func (v *Versta) WorktreeAction(action, target string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		return v.s.c.WorktreeAction(action, target)
	})
}

func (v *Versta) TestRevision(head, command string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.TestRevision(head, strings.TrimSpace(command)) })
}

func (v *Versta) PublishChecked(head string) error {
	return v.s.act(func() ([]proto.Command, error) {
		w := &v.s.c.Workspace
		if w.Test == nil || !w.Test.Passed || w.Test.Head != head || w.Head != head || w.Pushing || w.Committing || len(w.Commits) == 0 || w.PR != nil {
			return nil, errNoRequest
		}
		return v.s.c.CreatePR(w.Commits[0].Subject, "Tests passed on "+head+".")
	})
}
