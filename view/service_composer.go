package view

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// 输入框和它上方的卡片：发送、打断、附件、草稿、审批和提问。

// Prompt sends text to the open session. It returns once the kernel has
// confirmed it: the turn runs on, and its progress arrives as patches.
func (v *Versta) Prompt(sessionID, text string) error {
	return v.s.composerAction(sessionID, func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.Prompt(text)
	})
}

// ContinueTurn dispatches a localized continuation prompt without sweeping
// staged DraftImages from the composer.
func (v *Versta) ContinueTurn(sessionID string) error {
	return v.s.composerAction(sessionID, func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		if v.s.c.Busy {
			return nil, proto.Errorf("busy", "a turn is already running")
		}
		return v.s.c.ContinuePrompt(locales.ContinuePrompt())
	})
}

// DismissSendResolution clears a reconnect receipt resolution once the
// composer has reconciled its local draft and banner state.
func (v *Versta) DismissSendResolution(id string) error {
	return v.s.act(func() ([]proto.Command, error) {
		v.s.c.DismissResolvedSend(id)
		return nil, nil
	})
}

// SetPendingDrafts reports how many sessions currently have unsaved local
// drafts so native desktop close/quit confirmation can warn before discarding
// them.
func (v *Versta) SetPendingDrafts(count int) error {
	if count < 0 {
		count = 0
	}
	return v.s.act(func() ([]proto.Command, error) {
		v.s.pendingDrafts = count
		return nil, nil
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

func isComposerMutation(cmd proto.Command) bool {
	if !cmd.Receipt {
		return false
	}
	switch cmd.Method {
	case proto.MethodSideAsk, proto.MethodSideCancel:
		return false
	}
	return true
}

// composerAction serializes attachment mutations and prompt/command dispatch
// for the same session. Wait outside the loop so replies can still be applied.
func (s *Store) composerAction(id string, fn func() ([]proto.Command, error)) error {
	done := make(chan error, 1)
	var closed <-chan struct{}
	var token uint64
	var lastID string
	waiting := false
	err := s.act(func() ([]proto.Command, error) {
		if id != "" && s.composerWrites[id] != 0 {
			return nil, proto.Errorf("busy", "composer request still pending")
		}
		cmds, err := fn()
		if err != nil {
			return nil, err
		}
		var watched []proto.Command
		for _, cmd := range cmds {
			if isComposerMutation(cmd) {
				watched = append(watched, cmd)
			}
		}
		if len(watched) == 0 {
			return cmds, nil
		}
		if id != "" {
			if s.composerWrites == nil {
				s.composerWrites = map[string]uint64{}
			}
			s.composerWriteSeq++
			token = s.composerWriteSeq
			s.composerWrites[id] = token
		}
		closed = s.outClosed
		waiting = true
		lastID = watched[len(watched)-1].ID
		rem := len(watched)
		var firstErr error
		for _, cmd := range watched {
			s.c.OnResult(cmd.ID, func(e error) {
				if e != nil && firstErr == nil {
					firstErr = e
				}
				rem--
				if rem > 0 {
					return
				}
				if id != "" && s.composerWrites[id] == token {
					delete(s.composerWrites, id)
				}
				s.dirty = true
				done <- firstErr
			})
		}
		return cmds, nil
	})
	if err != nil || !waiting {
		return err
	}
	if closed == nil {
		return <-done
	}
	select {
	case err := <-done:
		return err
	case <-closed:
		if id != "" {
			cleanup := func() {
				if s.composerWrites[id] == token {
					delete(s.composerWrites, id)
					s.dirty = true
				}
			}
			select {
			case s.jobs <- cleanup:
			default:
				go func() { s.jobs <- cleanup }()
			}
		}
		return proto.Errorf("uncertain", "%s (%s)", locales.SendUnconfirmed(), lastID)
	}
}

// Submit sends what the composer holds to the session sessionID, as what
// it means now: the answer to the model's question, words declining the
// step waiting for approval, a / command, a ! shell command, or a prompt,
// queued while a turn runs. answers is the request the user was answering
// when writing it, "" for none.
func (v *Versta) Submit(sessionID, text, answers string) error {
	return v.s.composerAction(sessionID, func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.submit(text, answers)
	})
}

// Steer sends text the other way than Submit does while a turn runs: into
// the turn, after its current tool calls, or, when the user has Return do
// that, queued for the next.
func (v *Versta) Steer(sessionID, text string) error {
	return v.s.composerAction(sessionID, func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.sendPrompt(strings.TrimSpace(text), v.s.c.Can(proto.CanSteer) && !v.s.enterSteers())
	})
}

// DismissSide puts the answer to a question asked aside away and cancels any
// in-flight side question.
func (v *Versta) DismissSide() error {
	return v.s.act(func() ([]proto.Command, error) {
		return v.s.c.DismissSide(), nil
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
func (v *Versta) AttachFiles(ctx context.Context, sessionID string) ([]string, error) {
	if v.s.host == nil {
		return []string{}, nil
	}
	target, cwd := v.attachmentTarget(sessionID)
	if target == nil {
		return nil, errNoSession
	}
	paths, err := v.s.host.ChooseFiles(ctx)
	if err != nil {
		return []string{}, err
	}
	return v.attachPaths(target, cwd, paths)
}

// AttachDropped attaches the files just dropped on the window from where they
// are: the page has only their names and what is in them. It says whether it
// knew them.
func (v *Versta) AttachDropped(sessionID string, names []string) (bool, error) {
	target, cwd := v.attachmentTarget(sessionID)
	if target == nil {
		return false, errNoSession
	}
	var paths []string
	for range 10 { // the drop reaches the page and here on ways of their own
		v.s.call(func() {
			if len(names) > 0 && len(names) == len(v.s.dropped) && time.Since(v.s.droppedAt) < 2*time.Second {
				paths, v.s.dropped = v.s.dropped, nil
			}
		})
		if paths != nil {
			_, err := v.attachPaths(target, cwd, paths)
			return true, err
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false, nil
}

// AttachImage attaches an image or file pasted or dropped into the page, as base64.
func (v *Versta) AttachImage(sessionID, name, data string) error {
	return v.AttachImages(sessionID, []string{name}, []string{data})
}

// AttachImages appends a dropped or pasted batch in selection order.
func (v *Versta) AttachImages(sessionID string, names, data []string) error {
	if len(names) != len(data) {
		return errors.New("invalid attachment batch")
	}
	target, _ := v.attachmentTarget(sessionID)
	if target == nil {
		return errNoSession
	}
	var batch []proto.Image
	for i, encoded := range data {
		b, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return err
		}
		batch, err = addAttachment(batch, names[i], b)
		if err != nil {
			return err
		}
	}
	return v.commitAttachments(target, batch)
}

// Detach takes an attachment back.
func (v *Versta) Detach(id string) error {
	var session string
	v.s.call(func() { session = v.s.currentID() })
	return v.s.composerAction(session, func() ([]proto.Command, error) {
		if err := v.s.isCurrent(session); err != nil {
			return nil, err
		}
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
	return v.s.composerAction(sessionID, func() ([]proto.Command, error) {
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
func (v *Versta) SetDraft(ctx context.Context, sessionID, text, base, writeID string) (string, error) {
	done := make(chan error, 1)
	err := v.s.act(func() ([]proto.Command, error) {
		return v.s.c.SaveDraft(sessionID, text, base, writeID, func(e error) { done <- e })
	})
	if err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case err = <-done:
		if err != nil {
			return "", err
		}
		return proto.DraftBase([]byte(text), writeID), nil
	}
}

func (v *Versta) ChangeQueued(id, text string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.ChangeQueued(id, text) })
}

func (v *Versta) ResumeQueue(sessionID string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if sessionID == "" || sessionID != v.s.currentID() {
			return nil, errNoSession
		}
		return v.s.c.ResumeQueue()
	})
}

// Unqueue takes back a prompt waiting for the turn to end.
func (v *Versta) Unqueue(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Unqueue(id) })
}

// SendNow sends a queued prompt into the running turn.
func (v *Versta) SendNow(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.SendNow(id) })
}

// SetModel, SetEffort and SetMode change the open session's settings and
// remember recent choices for new sessions.
func (v *Versta) SetModel(model string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		if v.s.c.Current.Engine != "" {
			mod := model
			return v.s.c.Update(proto.SessionUpdate{Model: &mod})
		}
		acc := v.s.c.Current.Account
		mod := model
		if ref := v.s.refOf(model); ref != nil {
			acc, mod = ref.Account, ref.Model
		} else if acc == "" {
			acc = v.s.account()
		}
		u := proto.SessionUpdate{Model: &mod}
		if acc != "" {
			u.Account = &acc
		}
		cmds, err := v.s.c.Update(u)
		if err != nil {
			return nil, err
		}
		if v.s.c.Settings != nil {
			set := *v.s.c.Settings
			key := mod
			if acc != "" {
				key = acc + "/" + mod
			}
			set.RecentModels = slices.DeleteFunc(slices.Clone(set.RecentModels), func(x string) bool { return x == key || x == mod })
			set.RecentModels = append([]string{key}, set.RecentModels...)
			if len(set.RecentModels) > 24 {
				set.RecentModels = set.RecentModels[:24]
			}
			if acc != "" {
				set.Account = acc
			}
			set.Model = mod
			if save, err := v.s.c.SaveSettings(set); err == nil {
				cmds = append(cmds, save...)
			}
		}
		return cmds, nil
	})
}

// SetAccount switches the open Ogma session (and default account for new
// sessions) to another signed-in provider/account.
func (v *Versta) SetAccount(accountID string) error {
	return v.s.act(func() ([]proto.Command, error) {
		return v.s.switchAccount(accountID)
	})
}

// accountModel is the model a session with the account starts with.
func (s *Store) accountModel(a proto.Account) string {
	if s.c.Settings == nil {
		return s.accountModelOf(a, nil)
	}
	return s.accountModelOf(a, s.c.Settings.RecentModels)
}

// accountModelOf is the account's model used last, or its default.
func (s *Store) accountModelOf(a proto.Account, recents []string) string {
	prov := a.Provider
	if prov == "" {
		prov, _, _ = strings.Cut(a.ID, "/")
	}
	for _, r := range recents {
		if m, ok := strings.CutPrefix(r, a.ID+"/"); ok && m != "" {
			return strings.TrimPrefix(m, prov+"/")
		}
	}
	list := s.models[a.ID]
	if len(list) == 0 {
		return a.Model
	}
	picked := list[0].ID
	for _, m := range list {
		if m.Default {
			picked = m.ID
			break
		}
	}
	return strings.TrimPrefix(picked, prov+"/")
}

func (s *Store) switchAccount(accountID string) ([]proto.Command, error) {
	if accountID == "" {
		return nil, errNoRequest
	}
	var target *proto.Account
	for i := range s.c.Accounts {
		if s.c.Accounts[i].ID == accountID {
			target = &s.c.Accounts[i]
			break
		}
	}
	if target == nil {
		return nil, errNoRequest
	}
	// Remember the outgoing account's current model & effort before switching away.
	var recents []string
	var efforts map[string]string
	if s.c.Settings != nil {
		recents = slices.Clone(s.c.Settings.RecentModels)
		if len(s.c.Settings.AccountEfforts) > 0 {
			efforts = make(map[string]string, len(s.c.Settings.AccountEfforts)+1)
			for k, v := range s.c.Settings.AccountEfforts {
				efforts[k] = v
			}
		}
	}
	if cur := s.c.Current; cur != nil && cur.Engine == "" && cur.Account != "" {
		if cur.Model != "" {
			curProv, _, _ := strings.Cut(cur.Account, "/")
			curKey := cur.Account + "/" + strings.TrimPrefix(cur.Model, curProv+"/")
			recents = slices.DeleteFunc(recents, func(x string) bool { return x == curKey })
			recents = append([]string{curKey}, recents...)
			if len(recents) > 24 {
				recents = recents[:24]
			}
		}
		if efforts == nil {
			efforts = map[string]string{}
		}
		efforts[cur.Account] = cur.Effort
	}
	mod := s.accountModelOf(*target, recents)
	eff := efforts[accountID]
	var cmds []proto.Command
	if s.c.Current != nil && s.c.Current.Engine == "" {
		u := proto.SessionUpdate{Account: &accountID, Model: &mod, Effort: &eff}
		c, err := s.c.Update(u)
		if err != nil {
			return nil, err
		}
		cmds = append(cmds, c...)
	}
	if s.c.Settings != nil {
		set := *s.c.Settings
		set.Account = accountID
		set.Model = mod
		set.Effort = eff
		set.RecentModels = recents
		set.AccountEfforts = efforts
		if save, err := s.c.SaveSettings(set); err == nil {
			cmds = append(cmds, save...)
		}
	}
	return cmds, nil
}

// ToggleFavoriteModel pins or unpins a model in the model picker.
func (v *Versta) ToggleFavoriteModel(modelKey string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Settings == nil || modelKey == "" {
			return nil, errNoRequest
		}
		set := *v.s.c.Settings
		if slices.Contains(set.FavoriteModels, modelKey) {
			set.FavoriteModels = slices.DeleteFunc(slices.Clone(set.FavoriteModels), func(x string) bool { return x == modelKey })
		} else {
			set.FavoriteModels = append(slices.Clone(set.FavoriteModels), modelKey)
		}
		return v.s.c.SaveSettings(set)
	})
}

// SearchFiles returns up to 20 relative file paths in the open session's
// folder matching query (case-insensitive substring) for @ mentions.
func (v *Versta) SearchFiles(query string) []string {
	var cwd string
	var extras []string
	q := strings.ToLower(strings.TrimSpace(query))
	v.s.call(func() {
		if v.s.c.Current != nil && v.s.c.Current.Cwd != "" {
			cwd = v.s.c.Current.Cwd
		} else {
			cwd = v.s.c.Cwd
		}
		if v.s.c.MCP != nil {
			for _, ag := range v.s.c.MCP.Agents {
				if ag.Name != "" && (q == "" || strings.Contains(strings.ToLower("agent:"+ag.Name), q)) {
					extras = append(extras, "agent:"+ag.Name)
				}
			}
			for _, res := range v.s.c.MCP.Resources {
				item := res.Server + ":" + res.URI
				if res.URI != "" && (q == "" || strings.Contains(strings.ToLower(item), q)) {
					extras = append(extras, item)
				}
			}
		}
		curID := v.s.currentID()
		for _, sess := range v.s.c.Sessions {
			if sess.ID == curID || sess.Archived {
				continue
			}
			title := sessionTitle(sess)
			label := "session:" + sess.ID
			if q == "" || strings.Contains(strings.ToLower(label+" "+title), q) {
				extras = append(extras, label+"\t"+title)
				if len(extras) >= 12 {
					break
				}
			}
		}
	})
	if cwd == "" {
		return extras
	}
	files := searchProjectFiles(cwd, query, 20)
	// Include top-level directories matching query so users can @mention folders.
	if entries, err := os.ReadDir(cwd); err == nil {
		for _, de := range entries {
			if !de.IsDir() || strings.HasPrefix(de.Name(), ".") {
				continue
			}
			dirItem := de.Name() + "/"
			if q == "" || strings.Contains(strings.ToLower(dirItem), q) {
				files = append(files, dirItem)
			}
		}
	}
	return append(files, extras...)
}

func (v *Versta) SetEffort(effort string) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		cmds, err := v.s.c.Update(proto.SessionUpdate{Effort: &effort})
		if err != nil {
			return nil, err
		}
		if v.s.c.Settings != nil {
			set := *v.s.c.Settings
			efforts := make(map[string]string, len(set.AccountEfforts)+1)
			for k, val := range set.AccountEfforts {
				efforts[k] = val
			}
			key := v.s.c.Current.Account
			if v.s.c.Current.Engine != "" {
				key = "engine:" + v.s.c.Current.Engine
			} else if key == "" {
				key = v.s.account()
			}
			if key != "" {
				efforts[key] = effort
				set.AccountEfforts = efforts
			}
			if v.s.c.Current.Engine == "" {
				set.Effort = effort
			}
			if save, err := v.s.c.SaveSettings(set); err == nil {
				cmds = append(cmds, save...)
			}
		}
		return cmds, nil
	})
}

func (v *Versta) SetMode(mode string) error {
	return v.update(proto.SessionUpdate{Mode: &mode})
}

// SetAgent switches the open session's primary agent ("" for build, "plan", or
// a named agent from .versta/agents).
func (v *Versta) SetAgent(agent string) error {
	return v.update(proto.SessionUpdate{Agent: &agent})
}

func (v *Versta) update(u proto.SessionUpdate) error {
	return v.s.act(func() ([]proto.Command, error) {
		if v.s.c.Current == nil {
			return nil, errNoSession
		}
		return v.s.c.Update(u)
	})
}

// RunShell runs a command in the open session's folder, as !command does.
func (v *Versta) RunShell(sessionID, command string) error {
	return v.s.composerAction(sessionID, func() ([]proto.Command, error) {
		if err := v.s.isCurrent(sessionID); err != nil {
			return nil, err
		}
		return v.s.c.Shell(strings.TrimSpace(command))
	})
}
