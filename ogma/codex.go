package ogma

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// codexReviewCommand is what a Codex session's /review sends: the turn asks
// Codex for its own review (review/start) rather than prompting for one.
const codexReviewCommand = "/review"

// errInterrupted is a turn the agent ended because the user stopped it.
var errInterrupted = errors.New("interrupted")

// codexGoalWait is how long Codex has to go on with an active goal after one
// of its turns, before Versta's turn ends.
var codexGoalWait = 10 * time.Second

// codexGoalLimit is the longest objective Codex takes, in characters.
const codexGoalLimit = 4000

type obj = map[string]any

// codexRun is what one Versta turn takes from the app-server's messages. A
// goal makes Codex start turns of its own after the first: they are one here.
type codexRun struct {
	t      *externalTurn
	l      *codexLink
	ctx    context.Context
	review bool
	fin    chan error // receives once

	// Below is only used by the app-server's reader.
	emitted, thought, ended bool
	reviewText              string

	mu   sync.Mutex
	root string      // the turn the request started; a review runs in another
	wait *time.Timer // for the goal's next turn
}

// codex runs one turn. Codex owns the native thread, and its app-server stays
// for the turns after it; see codex_conn.go.
func (t *externalTurn) codex(ctx context.Context, text string, images []proto.Image) error {
	s := t.s
	link := s.warmCodex(ctx, t.x, t.path, t.agent)
	warm := link != nil
	plan := t.x.Agent == proto.AgentPlan
	var reply codexThreadReply
	if !warm {
		var err error
		if link, err = startCodex(ctx, t.path, t.x.Cwd, t.agent); err != nil {
			return err
		}
		link.loadPlugins(ctx, t.x.Cwd)
		if reply, text, err = t.openThread(ctx, link, text); err != nil {
			_ = link.kill()
			return err
		}
		s.keepLink(t.x.ID, link)
	}
	link.mu.Lock()
	link.stopping, link.turn = false, ""
	link.plog = s.protocolLog(ctx, "codex")
	link.stray = func(m codexMsg) { s.strayCodex(t.x.ID, link, m) }
	link.mu.Unlock()
	defer func() {
		link.mu.Lock()
		plog := link.plog
		link.plog = nil
		link.mu.Unlock()
		plog.Close()
	}()

	review := strings.TrimSpace(text) == codexReviewCommand && len(images) == 0
	params := obj{"threadId": link.thread}
	method := "turn/start"
	if review {
		// Inline on the session's thread: the review stays in its history.
		method = "review/start"
		params["target"], params["delivery"] = obj{"type": "uncommittedChanges"}, "inline"
	} else {
		input := codexInput(text, images)
		if note := uiNote(text, t.uiDue); note != "" {
			input = append(input, codexInput(note, nil)...)
		}
		params["input"] = input
	}
	model, effort := t.codexModel(ctx, link, reply, warm)
	if !review {
		if model != "" && model != link.applied.model {
			params["model"] = model
		}
		if effort != "" && (effort != link.applied.effort || t.x.Effort != "") {
			params["effort"] = effort
		}
		if warm && (link.applied.mode != t.x.Mode || link.applied.plan != plan) {
			// thread/resume changes nothing on a loaded thread.
			params["approvalPolicy"], params["sandboxPolicy"] = link.permissions(ctx, t.x.Mode, plan, t.x.Cwd)
		}
		if plan || link.applied.plan || !warm && t.x.RemoteID != "" {
			// The mode is per turn: {mode, settings}, where settings names
			// the model (required) and takes precedence over the turn's own.
			if plan && model == "" {
				return errors.New("Codex: plan mode needs a model, and the thread reported none")
			}
			if model != "" {
				mode := "default"
				if plan {
					mode = "plan"
				}
				settings := obj{"model": model, "developer_instructions": nil}
				if effort != "" {
					settings["reasoning_effort"] = effort
				}
				params["collaborationMode"] = obj{"mode": mode, "settings": settings}
			}
		}
		if err := t.codexGoal(ctx, link, text); err != nil {
			return err
		}
	}

	run := &codexRun{t: t, l: link, ctx: ctx, review: review, fin: make(chan error, 1)}
	run.attach()
	defer run.detach()
	id := 0
	if !warm {
		id = 3
	}
	raw, err := link.callAs(ctx, id, method, params)
	if err != nil {
		if ctx.Err() != nil {
			s.killLink(t.x.ID, link)
		}
		return err
	}
	link.applied = codexApplied{mode: t.x.Mode, plan: plan, model: model, effort: effort}
	var started struct {
		Turn struct{ ID string }
	}
	_ = json.Unmarshal(raw, &started)
	run.begun(started.Turn.ID)
	t.acceptPrompt()
	t.keepChoice(model, effort)
	return run.finish()
}

type codexThreadReply struct {
	Thread          struct{ ID string }
	Model           string
	ReasoningEffort string
}

// openThread resumes the session's thread on a new app-server, or starts one.
// It returns the prompt, which carries the conversation when the thread is gone.
func (t *externalTurn) openThread(ctx context.Context, link *codexLink, text string) (codexThreadReply, string, error) {
	policy, sandbox := codexPermissionPolicy(t.x.Mode, t.x.Agent == proto.AgentPlan)
	params := obj{"cwd": t.x.Cwd, "approvalPolicy": policy, "sandbox": sandbox}
	if tool := t.s.withPageTool(nil, t.x.ID, t.x.Cwd); len(tool) > 0 {
		params["config"] = obj{"mcp_servers." + tool[0].Name: obj{"url": tool[0].URL, "http_headers": tool[0].Headers}}
	}
	if t.x.Model != "" {
		params["model"] = t.x.Model
	}
	var raw json.RawMessage
	var err error
	if t.x.RemoteID != "" {
		resume := maps.Clone(params)
		resume["threadId"] = t.x.RemoteID
		raw, err = link.callAs(ctx, 2, "thread/resume", resume)
		// A turn that failed before Codex wrote its rollout file leaves a
		// thread that cannot be resumed.
		if err != nil && ctx.Err() == nil && (lostSession(err) || strings.Contains(strings.ToLower(err.Error()), "not found")) {
			if text, err = t.startOver(ctx, text); err != nil {
				return codexThreadReply{}, "", err
			}
		}
	}
	if t.x.RemoteID == "" {
		raw, err = link.callAs(ctx, 2, "thread/start", params)
	}
	var r codexThreadReply
	if err == nil {
		err = json.Unmarshal(raw, &r)
	}
	if err == nil && (r.Thread.ID == "" || t.x.RemoteID != "" && r.Thread.ID != t.x.RemoteID) {
		err = errors.New("Codex: unexpected thread")
	}
	if err == nil {
		err = t.s.opts.Store.SetRemoteID(ctx, t.x.ID, r.Thread.ID)
	}
	if err != nil {
		return r, "", err
	}
	link.mu.Lock()
	link.thread = r.Thread.ID
	link.mu.Unlock()
	link.applied = codexApplied{mode: t.x.Mode, plan: t.x.Agent == proto.AgentPlan, model: r.Model, effort: r.ReasoningEffort}
	return r, text, nil
}

func codexInput(text string, images []proto.Image) []obj {
	input := []obj{}
	if text != "" {
		input = append(input, obj{"type": "text", "text": text, "text_elements": []string{}})
	}
	for _, img := range images {
		if img.IsImage() {
			input = append(input, obj{"type": "image", "url": "data:" + img.MediaType + ";base64," + base64.StdEncoding.EncodeToString(img.Data)})
		} else {
			input = append(input, obj{"type": "text", "text": formatFileAttachment(img), "text_elements": []string{}})
		}
	}
	return input
}

// codexModel is the model and effort the turn runs with. What the user chose
// wins; a new thread otherwise keeps what Codex itself picked, from its own
// settings. An effort the model does not offer is never sent: Codex would pass
// it on, and the service refuses it.
func (t *externalTurn) codexModel(ctx context.Context, l *codexLink, r codexThreadReply, warm bool) (model, effort string) {
	model = firstNonEmpty(t.x.Model, r.Model, l.applied.model)
	fresh := !warm && t.x.RemoteID == "" && t.x.Model == ""
	effort = t.x.Effort
	if effort == "" && (fresh || model == l.applied.model) {
		effort = l.applied.effort
	}
	key := extModelKey(t.path, t.agent)
	models, _, _ := t.s.knownModels("codex", key)
	if len(models) == 0 && (t.x.Model != "" || t.x.Effort != "") {
		// The page has not read the list yet. This app-server knows it.
		if models = l.catalog(ctx, ""); len(models) > 0 {
			t.s.keepModels("codex", key, models, false)
		}
	}
	if m, ok := findModel(models, model); ok && !slices.Contains(m.Efforts, effort) {
		effort = m.DefaultEffort
	}
	return model, effort
}

func findModel(models []proto.Model, id string) (proto.Model, bool) {
	for _, m := range models {
		if m.ID == id && id != "" {
			return m, true
		}
	}
	return proto.Model{}, false
}

// keepChoice records what the turn really runs with when the session said
// nothing, or something else, so that the page shows the same.
func (t *externalTurn) keepChoice(model, effort string) {
	var p store.SessionPatch
	if model != "" && model != t.x.Model {
		p.Model = &model
	}
	if effort != t.x.Effort && (effort != "" || t.x.Effort != "") {
		p.Effort = &effort
	}
	if p.Model == nil && p.Effort == nil {
		return
	}
	bg := context.Background()
	// The user may have picked another since the turn began.
	if cur, err := t.s.host.Session(bg, t.x.ID); err != nil || cur.Model != t.x.Model || cur.Effort != t.x.Effort {
		return
	}
	if x, err := t.s.opts.Store.PatchSession(bg, t.x.ID, p); err == nil {
		t.x.Model, t.x.Effort = x.Model, x.Effort
		_ = t.s.host.Record(bg, x.ID, proto.EventSession, t.s.host.SessionProto(bg, x))
	}
}

// permissions are the turn/start overrides for a mode, with what the user's
// own Codex settings say about writing in the workspace.
func (l *codexLink) permissions(ctx context.Context, mode string, plan bool, cwd string) (policy string, sandbox obj) {
	policy, name := codexPermissionPolicy(mode, plan)
	switch name {
	case "danger-full-access":
		return policy, obj{"type": "dangerFullAccess"}
	case "read-only":
		return policy, obj{"type": "readOnly"}
	}
	var r struct {
		Config struct {
			Workspace struct {
				Roots      []string `json:"writable_roots"`
				Network    bool     `json:"network_access"`
				NoTmpdir   bool     `json:"exclude_tmpdir_env_var"`
				NoSlashTmp bool     `json:"exclude_slash_tmp"`
			} `json:"sandbox_workspace_write"`
		} `json:"config"`
	}
	_ = l.aside(ctx, "config/read", obj{"cwd": cwd, "includeLayers": false}, &r)
	w := r.Config.Workspace
	return policy, obj{"type": "workspaceWrite", "writableRoots": append([]string{}, w.Roots...), "networkAccess": w.Network,
		"excludeTmpdirEnvVar": w.NoTmpdir, "excludeSlashTmp": w.NoSlashTmp}
}

// codexGoal brings the thread's goal in line with the session's mode. In goal
// mode Codex goes on by itself, turn after turn, until it is done.
func (t *externalTurn) codexGoal(ctx context.Context, l *codexLink, text string) error {
	goalMode := t.x.Agent == proto.AgentGoal
	l.mu.Lock()
	active := l.goal == "active"
	l.mu.Unlock()
	if !goalMode && !active && t.x.RemoteID == "" {
		return nil
	}
	var cur struct{ Goal *struct{ Status string } }
	_ = l.aside(ctx, "thread/goal/get", obj{"threadId": l.thread}, &cur)
	status := ""
	if cur.Goal != nil {
		status = cur.Goal.Status
	}
	set := func(p obj) error {
		p["threadId"] = l.thread
		var r struct{ Goal struct{ Status string } }
		err := l.aside(ctx, "thread/goal/set", p, &r)
		if err == nil {
			l.mu.Lock()
			l.goal = r.Goal.Status
			l.mu.Unlock()
		}
		return err
	}
	switch {
	case !goalMode:
		if status == "active" {
			return set(obj{"status": "paused"})
		}
		return nil
	case status != "" && status != "complete":
		// Unfinished: go on with it. What the user says now is the prompt.
		return set(obj{"status": "active"})
	case strings.TrimSpace(text) == "":
		return nil
	}
	goal := []rune(text)
	if len(goal) > codexGoalLimit {
		goal = append(goal[:codexGoalLimit-1], '…') // the prompt has it whole
	}
	if err := set(obj{"objective": string(goal), "status": "active", "origin": "user"}); err != nil {
		return fmt.Errorf("Codex: could not set the goal: %w", err)
	}
	return nil
}

func (r *codexRun) attach() {
	r.l.mu.Lock()
	r.l.sink = r.take
	r.l.mu.Unlock()
	r.t.s.setCodexLink(r.t.ls, r.l)
}

func (r *codexRun) detach() {
	r.t.s.setCodexLink(r.t.ls, nil)
	r.l.mu.Lock()
	r.l.sink = nil
	r.l.mu.Unlock()
}

// begun names the turn, unless Codex already did, or already ended it.
func (r *codexRun) begun(turn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.root = turn
	r.l.mu.Lock()
	defer r.l.mu.Unlock()
	if r.l.turn == "" && len(r.fin) == 0 && r.wait == nil {
		r.l.turn = turn
	}
}

// end finishes the Versta turn, once.
func (r *codexRun) end(err error) {
	select {
	case r.fin <- err:
	default:
	}
}

// finish waits for the turn's end and leaves the app-server for the next.
func (r *codexRun) finish() error {
	var err error
	select {
	case err = <-r.fin:
	case <-r.l.done:
		select {
		case err = <-r.fin: // it ended the turn before it left
		default:
			err = errCodexGone
		}
	case <-r.ctx.Done():
		// Stopping did not work: what state Codex is in is not known.
		r.t.s.killLink(r.t.x.ID, r.l)
		return r.ctx.Err()
	}
	r.t.s.restLink(r.t.x.ID, r.l)
	return err
}

// take handles one message of the app-server, in the order they come.
func (r *codexRun) take(m codexMsg) {
	t := r.t
	if len(m.ID) > 0 {
		// Asking the user may take its time; the turn's other messages, and
		// other questions, go on.
		go r.ask(m)
		return
	}
	switch m.Method {
	case "turn/plan/updated":
		var p struct {
			ThreadID string
			Plan     []agentTodo
		}
		if json.Unmarshal(m.Params, &p) == nil && (p.ThreadID == "" || p.ThreadID == r.l.thread) {
			t.progress(p.Plan)
		}
		return
	case "account/rateLimits/updated":
		t.s.codexLimits(m.Params)
		return
	case "thread/goal/updated", "thread/goal/cleared":
		r.mu.Lock()
		if r.wait != nil && !r.l.goalActive() && r.wait.Stop() {
			r.end(nil) // done, or given up: no further turn comes
		}
		r.mu.Unlock()
		return
	case "turn/started", "turn/completed", "item/agentMessage/delta", "item/plan/delta", "item/started", "item/completed", "item/commandExecution/outputDelta",
		"item/reasoning/summaryTextDelta", "item/reasoning/summaryPartAdded":
	default:
		return
	}
	var p struct {
		ThreadID, ItemID, Delta string
		Item                    codexItem
		Turn                    struct {
			ID     string
			Status string
			Error  *struct{ Message string }
		}
	}
	if json.Unmarshal(m.Params, &p) != nil || p.ThreadID != r.l.thread || r.ended {
		return
	}
	switch m.Method {
	case "turn/started":
		r.mu.Lock()
		if r.wait != nil {
			r.wait.Stop()
			r.wait = nil
		}
		r.mu.Unlock()
	case "item/agentMessage/delta":
		if r.review {
			return // the review arrives whole, in exitedReviewMode
		}
		t.delta(p.Delta)
		r.emitted = true
	case "item/plan/delta":
		t.delta(p.Delta)
		r.emitted = true
	case "item/reasoning/summaryPartAdded":
		if r.thought {
			t.think("\n\n")
		}
	case "item/reasoning/summaryTextDelta":
		r.thought = true
		t.think(p.Delta)
	case "item/commandExecution/outputDelta":
		t.s.host.Stream(t.x.ID, proto.EventToolOutput, proto.ToolOutput{CallID: p.ItemID, Text: p.Delta})
	case "item/started":
		t.codexStep(p.Item, false)
	case "item/completed":
		t.codexStep(p.Item, true)
		if p.Item.Type == "exitedReviewMode" && r.review {
			r.reviewText = p.Item.Review
			t.delta(r.reviewText)
		}
		if p.Item.Type == "plan" {
			t.plan = p.Item.Text
		}
		if p.Item.Type == "plan" || p.Item.Type == "agentMessage" && !r.review {
			if !r.emitted {
				t.delta(p.Item.Text)
			}
			r.emitted = false
			t.newMessage()
		}
	case "turn/completed":
		r.completed(p.Turn.ID, p.Turn.Status, p.Turn.Error)
	}
}

func (r *codexRun) completed(id, status string, failure *struct{ Message string }) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, turn, ok := r.l.running(); ok && id != "" && id != turn && id != r.root {
		return // not this turn
	}
	r.l.setTurn("")
	var err error
	switch {
	case status == "interrupted" && r.l.stopped():
		err = errInterrupted
	case failure != nil:
		err = errors.New(failure.Message)
	case status != "completed":
		err = errors.New("Codex: " + status)
	case r.review && strings.TrimSpace(r.reviewText) == "":
		err = fmt.Errorf("Codex: the review finished without a result")
	case r.l.stopped():
		err = errInterrupted // it ended just as the user stopped it
	case r.l.goalActive():
		// Codex starts the goal's next turn by itself.
		r.wait = time.AfterFunc(codexGoalWait, func() { r.end(nil) })
		return
	}
	r.ended = true
	if err == nil {
		r.t.leaveCommands()
	}
	r.end(err)
}

// codexLimits passes on the account's limits as Codex reports them while the
// turn spends them: the quota stays current without a read of its own.
func (s *Server) codexLimits(params json.RawMessage) {
	var u struct {
		RateLimits *codexRateLimits `json:"rateLimits"`
	}
	if json.Unmarshal(params, &u) == nil {
		if q, ok := u.RateLimits.quota(); ok {
			s.host.Broadcast(proto.EventQuota, proto.QuotaUpdate{Account: "engine:codex", Quota: q})
		}
	}
}

// strayCodex takes what the app-server says between turns. Codex starts turns
// by itself, as when a sub-agent it left working reports back: each is shown
// as a turn of the session.
func (s *Server) strayCodex(id string, l *codexLink, m codexMsg) {
	if len(m.ID) > 0 {
		_ = l.write(obj{"id": m.ID, "error": obj{"code": -32000, "message": "versta: no turn is running"}})
		return
	}
	if m.Method == "account/rateLimits/updated" {
		s.codexLimits(m.Params)
		return
	}
	if m.Method != "turn/started" {
		return
	}
	var p struct{ ThreadID string }
	if json.Unmarshal(m.Params, &p) != nil || p.ThreadID != l.thread {
		return
	}
	t, ctx, cancel, ok := s.ownTurn(id, l)
	if !ok {
		return
	}
	l.mu.Lock()
	l.stopping = false
	l.mu.Unlock()
	run := &codexRun{t: t, l: l, ctx: ctx, fin: make(chan error, 1)}
	run.attach()
	go func() {
		defer cancel()
		err := run.finish()
		run.detach()
		s.endExternal(t.ls, t, ctx.Err() != nil, err)
	}()
}

// codexItem is a thing Codex did in a turn, as item/started and
// item/completed tell of it.
type codexItem struct {
	ID, Type, Text, Review string

	Status           string
	Command          string
	AggregatedOutput string
	Changes          []struct {
		Path, Diff string
		Kind       struct{ Type string }
	}
	Server, Tool string
	Arguments    map[string]any
	Result       struct{ Content json.RawMessage }
	Error        *struct{ Message string }
	Query        string
	Prompt       string
}

// codexStep shows a tool call of Codex; other items are none.
func (t *externalTurn) codexStep(it codexItem, ended bool) {
	failed := it.Status == "failed" || it.Status == "declined"
	output := ""
	switch it.Type {
	case "commandExecution":
		t.step(it.ID, "shell", map[string]any{"command": it.Command})
		output = it.AggregatedOutput
	case "fileChange":
		// One item may change several files; each is a row.
		for i, c := range it.Changes {
			id := fmt.Sprintf("%s/%d", it.ID, i)
			name, args := "edit_file", patchArgs(c.Path, c.Diff)
			if c.Kind.Type == "add" && !strings.HasPrefix(c.Diff, "@@") {
				name, args = "write_file", map[string]any{"path": c.Path, "content": c.Diff}
			}
			t.step(id, name, args)
			if ended {
				t.stepEnd(id, "", failed)
			}
		}
		return
	case "mcpToolCall":
		t.step(it.ID, "mcp__"+it.Server+"__"+it.Tool, it.Arguments)
		if output = blockText(it.Result.Content); it.Error != nil {
			output = it.Error.Message
		}
	case "dynamicToolCall":
		t.step(it.ID, it.Tool, it.Arguments)
	case "webSearch":
		t.step(it.ID, "web_search", map[string]any{"query": it.Query})
	case "collabAgentToolCall":
		t.step(it.ID, "task", map[string]any{"prompt": or(it.Prompt, it.Tool)})
	default:
		return
	}
	if ended {
		t.stepEnd(it.ID, output, failed)
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
