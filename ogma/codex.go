package ogma

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/shqingda/versta/proto"
)

// codexReviewCommand is what a Codex session's /review sends: the turn asks
// Codex for its own review (review/start) rather than prompting for one.
const codexReviewCommand = "/review"

// errCodexInterrupted is a turn Codex ended because the user stopped it.
var errCodexInterrupted = errors.New("Codex: interrupted")

// codexLink is the running turn's app-server connection, which lets the user
// steer and stop that turn in Codex itself: a second app-server process
// would not see the turn.
type codexLink struct {
	mu       sync.Mutex
	enc      *json.Encoder
	next     int
	replies  map[int]chan codexReply
	thread   string
	turn     string
	stopping bool
	closed   bool
}

type codexReply struct {
	result json.RawMessage
	err    error
}

// codexFirstCallID leaves 1–3 to the handshake and the turn's own requests.
const codexFirstCallID = 100

func (l *codexLink) write(v any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.enc.Encode(v)
}

// call sends a request on the turn's connection and waits for its answer.
func (l *codexLink) call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return nil, errors.New("Codex turn already ended")
	}
	id := codexFirstCallID + l.next
	l.next++
	ch := make(chan codexReply, 1)
	l.replies[id] = ch
	err := l.enc.Encode(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		delete(l.replies, id)
	}
	l.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case r := <-ch:
		return r.result, r.err
	case <-ctx.Done():
		l.mu.Lock()
		delete(l.replies, id)
		l.mu.Unlock()
		return nil, ctx.Err()
	}
}

// deliver hands a response to the call waiting for it; false when the id is
// not one of call's.
func (l *codexLink) deliver(id int, result json.RawMessage, err error) bool {
	l.mu.Lock()
	ch, ok := l.replies[id]
	delete(l.replies, id)
	l.mu.Unlock()
	if ok {
		ch <- codexReply{result, err}
	}
	return ok
}

// close fails the calls still waiting: the connection is gone.
func (l *codexLink) close() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closed = true
	for id, ch := range l.replies {
		ch <- codexReply{err: errors.New("Codex app-server disconnected")}
		delete(l.replies, id)
	}
}

// running is the thread and turn under way, once Codex has named the turn.
func (l *codexLink) running() (thread, turn string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.thread, l.turn, !l.closed && l.thread != "" && l.turn != ""
}

func (l *codexLink) setTurn(thread, turn string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if turn != "" {
		l.thread, l.turn = thread, turn
	}
}

// steer adds text to the running turn (turn/steer). Codex refuses it once the
// turn it names has ended, so the text never lands in the next one.
func (l *codexLink) steer(ctx context.Context, text string) error {
	thread, turn, ok := l.running()
	if !ok {
		return errors.New("Codex has not started the turn yet")
	}
	_, err := l.call(ctx, "turn/steer", map[string]any{
		"threadId":       thread,
		"input":          []map[string]any{{"type": "text", "text": text, "text_elements": []string{}}},
		"expectedTurnId": turn,
	})
	return err
}

// interrupt asks Codex to stop the running turn (turn/interrupt); the turn
// then ends with status "interrupted".
func (l *codexLink) interrupt(ctx context.Context) error {
	thread, turn, ok := l.running()
	if !ok {
		return errors.New("Codex has not started the turn yet")
	}
	l.mu.Lock()
	l.stopping = true
	l.mu.Unlock()
	_, err := l.call(ctx, "turn/interrupt", map[string]any{"threadId": thread, "turnId": turn})
	return err
}

func (l *codexLink) stopped() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopping
}

// A single stdio conversation per turn. Codex owns the native thread.
func (t *externalTurn) codex(ctx context.Context, text string, images []proto.Image) error {
	cmd := exec.CommandContext(ctx, t.path, "app-server")
	cmd.Dir = t.x.Cwd
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	// Only a stop kills the whole group: a turn that ends by itself may leave
	// something running on purpose.
	killsGroup(cmd, out)
	if err = cmd.Start(); err != nil {
		return err
	}
	defer func() { in.Close(); cmd.Process.Kill(); cmd.Wait() }()
	link := &codexLink{enc: json.NewEncoder(in), replies: map[int]chan codexReply{}}
	t.s.setCodexLink(t.ls, link)
	defer func() {
		t.s.setCodexLink(t.ls, nil)
		link.close()
	}()
	type obj = map[string]any
	send := func(id int, method string, p obj) error {
		m := obj{"method": method, "params": p}
		if id != 0 {
			m["id"] = id
		}
		return link.write(m)
	}
	review := strings.TrimSpace(text) == codexReviewCommand && len(images) == 0
	var reviewText string
	plan := t.x.Agent == proto.AgentPlan
	initParams := obj{"clientInfo": obj{"name": "versta", "version": "1"}}
	if plan || t.x.RemoteID != "" {
		// Codex 0.177.4+: turn/start's collaborationMode is an experimental
		// field, accepted only from a client that opted into experimentalApi.
		// Opt in on resumed turns too so switching out of plan mode resets to "default".
		initParams["capabilities"] = obj{"experimentalApi": true}
	}
	if err = send(1, "initialize", initParams); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, proto.MaxLine)
	plog := t.s.protocolLog(ctx, "codex")
	defer plog.Close()
	var thread string
	var rootTurn string
	var emitted, thought bool
	var resuming bool
	buildThreadParams := func() obj {
		approvalPolicy, sandbox := codexPermissionPolicy(t.x.Mode, t.x.Agent == proto.AgentPlan)
		p := obj{"cwd": t.x.Cwd, "approvalPolicy": approvalPolicy, "sandbox": sandbox}
		if t.x.Model != "" {
			p["model"] = t.x.Model
		}
		return p
	}
	for sc.Scan() {
		plog.Line(sc.Bytes())
		var m struct {
			ID     json.RawMessage
			Method string
			Result json.RawMessage
			Error  *struct{ Message string }
			Params json.RawMessage
		}
		if err = json.Unmarshal(sc.Bytes(), &m); err != nil {
			return err
		}
		if m.Method == "" {
			var id int
			if json.Unmarshal(m.ID, &id) == nil && id >= codexFirstCallID {
				var callErr error
				if m.Error != nil {
					callErr = errors.New(m.Error.Message)
				}
				link.deliver(id, m.Result, callErr)
				continue
			}
		}
		var res struct {
			Thread          struct{ ID string }
			ReviewThreadID  string
			Turn            struct{ ID string }
			Model           string
			ReasoningEffort string
		}
		_ = json.Unmarshal(m.Result, &res)
		if m.Error != nil {
			// If a previous turn failed before Codex wrote its rollout file,
			// thread/resume fails with "no rollout found"; clear RemoteID and
			// seamlessly recover with a fresh thread/start carrying prior context.
			if resuming && string(m.ID) == "2" && (lostSession(errors.New(m.Error.Message)) || strings.Contains(strings.ToLower(m.Error.Message), "not found")) {
				resuming = false
				if text, err = t.startOver(ctx, text); err != nil {
					return err
				}
				if err = send(2, "thread/start", buildThreadParams()); err != nil {
					return err
				}
				continue
			}
			return errors.New(m.Error.Message)
		}
		if m.Method == "" {
			switch string(m.ID) {
			case "1":
				if err = send(0, "initialized", obj{}); err != nil {
					return err
				}
				p := buildThreadParams()
				method := "thread/start"
				if t.x.RemoteID != "" {
					method = "thread/resume"
					p["threadId"] = t.x.RemoteID
					resuming = true
				}
				err = send(2, method, p)
			case "2":
				thread = res.Thread.ID
				if thread == "" || t.x.RemoteID != "" && thread != t.x.RemoteID {
					return errors.New("Codex: unexpected thread")
				}
				if err = t.s.opts.Store.SetRemoteID(ctx, t.x.ID, thread); err != nil {
					return err
				}
				if review {
					// Inline on the session's thread: the review stays in its history.
					err = send(3, "review/start", obj{
						"threadId": thread,
						"target":   obj{"type": "uncommittedChanges"},
						"delivery": "inline",
					})
					break
				}
				if t.x.Agent == proto.AgentGoal && text != "" {
					_ = send(0, "thread/goal/set", obj{"threadId": thread, "objective": text, "origin": "user"})
				}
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
				turnParams := obj{"threadId": thread, "input": input}
				if t.x.Effort != "" {
					turnParams["effort"] = t.x.Effort
				}
				if plan || resuming {
					// Plan/default collaborationMode is per turn: {mode, settings},
					// where settings names the model (required) the thread runs on.
					model := firstNonEmpty(t.x.Model, res.Model)
					if plan && model == "" {
						return errors.New("Codex: plan mode needs a model, and the thread reported none")
					}
					if model != "" {
						modeName := "default"
						if plan {
							modeName = "plan"
						}
						settings := obj{"model": model, "developer_instructions": nil}
						if effort := firstNonEmpty(t.x.Effort, res.ReasoningEffort); effort != "" {
							settings["reasoning_effort"] = effort
						}
						turnParams["collaborationMode"] = obj{"mode": modeName, "settings": settings}
					}
				}
				err = send(3, "turn/start", turnParams)
			case "3":
				if review && res.ReviewThreadID != "" {
					thread = res.ReviewThreadID
				}
				rootTurn = res.Turn.ID
				link.setTurn(thread, res.Turn.ID)
				t.acceptPrompt()
			}
			if err != nil {
				return err
			}
			continue
		}
		if m.Method == "account/rateLimits/updated" {
			// Codex reports the account's limits as the turn spends them:
			// the quota stays current without a read of its own.
			var u struct {
				RateLimits *codexRateLimits `json:"rateLimits"`
			}
			if json.Unmarshal(m.Params, &u) == nil {
				if q, ok := u.RateLimits.quota(); ok {
					t.s.host.Broadcast(proto.EventQuota, proto.QuotaUpdate{Account: "engine:codex", Quota: q})
				}
			}
			continue
		}
		if m.ID == nil && m.Method != "item/agentMessage/delta" && m.Method != "item/plan/delta" && m.Method != "item/started" && m.Method != "item/completed" && m.Method != "item/reasoning/summaryTextDelta" && m.Method != "item/reasoning/summaryPartAdded" && m.Method != "turn/started" && m.Method != "turn/completed" {
			continue
		}
		var p struct {
			ThreadID, ItemID, Delta, Reason, Command, GrantRoot string

			Item codexItem
			Turn struct {
				ID     string
				Status string
				Error  *struct{ Message string }
			}
		}
		if err = json.Unmarshal(m.Params, &p); err != nil {
			return err
		}
		if m.ID != nil {
			response := obj{"id": m.ID}
			switch m.Method {
			case "item/commandExecution/requestApproval", "item/fileChange/requestApproval":
				a := proto.Approval{CallID: p.ItemID, Tool: "Codex", Kind: "exec", Command: p.Command, Reason: p.Reason, Args: m.Params}
				if m.Method == "item/fileChange/requestApproval" {
					a.Kind = "write"
					if p.GrantRoot != "" {
						a.Paths = []string{p.GrantRoot}
					}
				}
				decision := "decline"
				if p.ThreadID == thread && t.approve(ctx, a) {
					decision = "accept"
				}
				response["result"] = obj{"decision": decision}
			default:
				response["error"] = obj{"code": -32601, "message": "Unsupported request"}
			}
			if err = link.write(response); err != nil {
				return err
			}
			continue
		}
		if thread == "" || p.ThreadID != thread {
			continue
		}
		switch m.Method {
		case "turn/started":
			link.setTurn(thread, p.Turn.ID)
		case "item/agentMessage/delta":
			if review {
				continue // the review arrives whole, in exitedReviewMode
			}
			t.delta(p.Delta)
			emitted = true
		case "item/plan/delta":
			t.delta(p.Delta)
			emitted = true
		case "item/reasoning/summaryPartAdded":
			if thought {
				t.think("\n\n")
			}
		case "item/reasoning/summaryTextDelta":
			thought = true
			t.think(p.Delta)
		case "item/started":
			t.codexStep(p.Item, false)
		case "item/completed":
			t.codexStep(p.Item, true)
			if p.Item.Type == "plan" {
				if !emitted {
					t.delta(p.Item.Text)
				}
				emitted = false
				t.newMessage()
			}
			if p.Item.Type == "exitedReviewMode" && review {
				reviewText = p.Item.Review
				t.delta(reviewText)
			}
			if p.Item.Type == "agentMessage" && !review {
				if !emitted {
					t.delta(p.Item.Text)
				}
				emitted = false
				t.newMessage()
			}
		case "turn/completed":
			if _, turn, ok := link.running(); ok && p.Turn.ID != "" && p.Turn.ID != turn && (rootTurn == "" || p.Turn.ID != rootTurn) {
				continue // not this turn
			}
			if p.Turn.Status == "interrupted" && link.stopped() {
				return errCodexInterrupted
			}
			if p.Turn.Error != nil {
				return errors.New(p.Turn.Error.Message)
			}
			if p.Turn.Status != "completed" {
				return errors.New("Codex: " + p.Turn.Status)
			}
			if review && strings.TrimSpace(reviewText) == "" {
				return fmt.Errorf("Codex: the review finished without a result")
			}
			t.acceptPrompt()
			return nil
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if sc.Err() != nil {
		return sc.Err()
	}
	return errors.New("Codex app-server disconnected")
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

func (s *Server) setCodexLink(ls *liveSession, link *codexLink) {
	if ls == nil {
		return
	}
	s.mu.Lock()
	ls.codex = link
	s.mu.Unlock()
}

// codexStopGrace is how long a Codex turn has to end after turn/interrupt
// before its app-server is killed.
var codexStopGrace = 10 * time.Second

// codexInterruptWait is how long Codex has to answer turn/interrupt.
var codexInterruptWait = 2 * time.Second

// stopCodex has Codex interrupt its running turn, so the thread records the
// stop; when Codex cannot, or does not end the turn in time, the turn's
// process is killed as before.
func stopCodex(link *codexLink, kill context.CancelFunc, wait, grace time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if err := link.interrupt(ctx); err != nil {
		kill()
		return
	}
	time.AfterFunc(grace, kill)
}
