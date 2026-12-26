package ogma

import (
	"context"
	"encoding/json"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/proto"
)

// Ogma 发来的通知：更新会话状态，再翻译成 Versta 的事件。

func (s *Server) HandleExtension(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "_ogma/hooks/run":
		return s.runToolHooks(ctx, params)

	case "_ogma/session/steered":
		var ev struct {
			SessionID  string `json:"sessionId"`
			SteeringID string `json:"steeringId"`
			State      string `json:"state"`
		}
		if err := json.Unmarshal(params, &ev); err != nil {
			return nil, nil
		}
		s.mu.Lock()
		ls := s.byOgma[acp.SessionID(ev.SessionID)]
		if ls == nil {
			s.mu.Unlock()
			return nil, nil
		}
		removed, snap := s.popQueuedBySteeringIDLocked(ls, ev.SteeringID)
		verstaID := ls.verstaID
		if removed == nil {
			// Notification arrived before _ogma/session/steer response.
			ls.settledSteers[ev.SteeringID] = ev.State
			s.mu.Unlock()
			return nil, nil
		}
		s.mu.Unlock()
		s.finishSteer(ctx, verstaID, *removed, ev.State, snap)
		return nil, nil

	case "_ogma/session/side_question_chunk":
		var ev struct {
			SessionID  string `json:"sessionId"`
			QuestionID string `json:"questionId"`
			Text       string `json:"text"`
		}
		if err := json.Unmarshal(params, &ev); err != nil || ev.Text == "" {
			return nil, nil
		}
		s.mu.Lock()
		ls := s.byOgma[acp.SessionID(ev.SessionID)]
		s.mu.Unlock()
		if ls != nil {
			s.host.Stream(ls.verstaID, proto.EventSideChunk, proto.SideChunk{
				QuestionID: ev.QuestionID,
				Text:       ev.Text,
			})
		}
		return nil, nil

	case "_ogma/session/fallback":
		var ev struct {
			SessionID string `json:"sessionId"`
			Model     string `json:"model"`
		}
		if err := json.Unmarshal(params, &ev); err != nil {
			return nil, nil
		}
		s.mu.Lock()
		ls := s.byOgma[acp.SessionID(ev.SessionID)]
		s.mu.Unlock()
		if ls != nil {
			_ = s.host.Record(ctx, ls.verstaID, proto.EventFallback, proto.Fallback{To: ev.Model})
		}
		return nil, nil

	case "_ogma/session/retry":
		var ev retryNote
		if err := json.Unmarshal(params, &ev); err != nil {
			return nil, nil
		}
		s.mu.Lock()
		ls := s.byOgma[acp.SessionID(ev.SessionID)]
		s.mu.Unlock()
		if ls != nil {
			_ = s.host.Record(ctx, ls.verstaID, proto.EventRetry, proto.Retry{Attempt: ev.Attempt, Error: ev.Error, DelayMS: ev.DelayMS})
		}
		return nil, nil

	case "_ogma/accounts/event":
		var ev struct {
			Event struct {
				Type            string `json:"type"`
				URL             string `json:"url"`
				Code            string `json:"code"`
				CodeURL         string `json:"codeUrl"`
				UserCode        string `json:"userCode"`
				VerificationURI string `json:"verificationUri"`
			} `json:"event"`
		}
		if json.Unmarshal(params, &ev) == nil {
			code := ev.Event.UserCode
			if code == "" {
				code = ev.Event.Code
			}
			codeURL := ev.Event.VerificationURI
			if codeURL == "" {
				codeURL = ev.Event.CodeURL
			}
			lp := proto.LoginProgress{URL: ev.Event.URL, Code: code, CodeURL: codeURL}
			if lp.URL != "" || lp.Code != "" || lp.CodeURL != "" {
				s.host.Broadcast(proto.EventLogin, lp)
			}
		}
		return nil, nil

	case "_ogma/accounts/prompt":
		var ask struct {
			Prompt struct {
				Type string `json:"type"`
			} `json:"prompt"`
		}
		_ = json.Unmarshal(params, &ask)
		s.loginMu.Lock()
		key := s.loginKey
		s.loginMu.Unlock()
		if key != "" && (ask.Prompt.Type == "secret" || ask.Prompt.Type == "text") {
			return map[string]string{"value": key}, nil
		}
		// A sign-in in the browser also takes the page's address pasted in,
		// which Versta has no place for: the question stays open until the
		// browser comes back or the user gives up.
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return nil, acp.NewMethodNotFound(method)
}

func (s *Server) SessionUpdate(ctx context.Context, n *acp.UpdateSessionNotification) error {
	s.touchActivity()
	s.mu.Lock()
	ls := s.byOgma[n.SessionID]
	if ls == nil {
		// Child subagent session update: forward tool calls as task.step on parent.
		if link, ok := s.childParent[n.SessionID]; ok {
			_ = link.state.Apply(n)
			if s.terminalUpdateLocked(link.parent, link.state, n) {
				return nil
			}
			if sub, ok := n.Update.Variant.(*acp.SubagentUpdate); ok {
				// One of its own: what it does shows under the same call.
				if _, known := s.childParent[sub.SessionID]; !known {
					s.childParent[sub.SessionID] = childLink{parent: link.parent, callID: link.callID, nested: true, state: state.New(sub.SessionID)}
				}
			}
			if tc, ok := n.Update.Variant.(*acp.ToolCallUpdate); ok {
				if name, ok := tc.Name.Get(); ok && name != "" {
					raw, _ := tc.RawInput.Get()
					normName, normArgs := normalizeTool(mcpToolName(name, link.parent.mcp.names), raw)
					parentID := link.parent.verstaID
					step := proto.TaskStep{
						CallID: link.callID,
						Call:   proto.ToolCall{ID: string(tc.ToolCallID), Name: normName, Args: normArgs},
					}
					if in, ok := link.parent.graphCalls[acp.ToolCallID(link.callID)]; ok {
						step.CallID, step.Task = in.CallID, in.Task
					}
					link.parent.markActivity(time.Now())
					s.mu.Unlock()
					s.host.Stream(parentID, proto.EventTaskStep, step)
					return nil
				}
			}
		}
		s.mu.Unlock()
		return nil
	}
	_ = ls.state.Apply(n)
	if s.terminalUpdateLocked(ls, ls.state, n) {
		return nil
	}
	verstaID := ls.verstaID

	switch u := n.Update.Variant.(type) {
	case *acp.PlanUpdate:
		ls.markActivity(time.Now())
		s.mu.Unlock()
		s.host.Stream(verstaID, proto.EventPlanChanged, struct{}{})
		return nil
	case *acp.SubagentUpdate:
		ls.markActivity(time.Now())
		// A sub-agent is told of again with each change of its state.
		link, known := s.childParent[u.SessionID]
		if !known {
			link = childLink{parent: ls, state: state.New(u.SessionID)}
		}
		if link.callID == "" {
			task, _ := u.Description.Get()
			link.callID = s.subagentCallLocked(ls, task)
		}
		if id := ls.resumingCallLocked(u.SessionID); id != "" {
			link.callID = id
		}
		s.childParent[u.SessionID] = link
		s.mu.Unlock()
		return nil

	case *acp.AgentThoughtChunk:
		text, ok := u.Content.Text()
		if ok && text != "" {
			ls.thinkBuf.WriteString(text)
			ls.markActivity(time.Now())
			s.mu.Unlock()
			s.host.Stream(verstaID, proto.EventThinkingDelta, proto.Delta{Text: text})
			return nil
		}
		s.mu.Unlock()
		return nil

	case *acp.AgentMessageChunk:
		text, ok := u.Content.Text()
		if ok && text != "" {
			// Two replies with no call between them are two paragraphs.
			if ls.textOf != u.MessageID && ls.textBuf.Len() > 0 {
				text = "\n\n" + text
			}
			ls.textOf = u.MessageID
			ls.textBuf.WriteString(text)
			ls.markActivity(time.Now())
			s.mu.Unlock()
			s.host.Stream(verstaID, proto.EventTextDelta, proto.Delta{Text: text})
			return nil
		}
		s.mu.Unlock()
		return nil

	case *acp.ToolCallContentChunk:
		ls.markActivity(time.Now())
		// Told live; the result has it all. The state would keep every piece.
		if tc := ls.state.ToolCalls[u.ToolCallID]; tc != nil {
			tc.Content = nil
		}
		s.mu.Unlock()
		if c, ok := u.Content.Variant.(*acp.Content); ok {
			if text, ok := c.Content.Text(); ok {
				s.host.Stream(verstaID, proto.EventToolOutput, proto.ToolOutput{CallID: string(u.ToolCallID), Text: text})
			}
		}
		return nil

	case *acp.ToolCallUpdate:
		ls.markActivity(time.Now())
		s.toolCallLocked(ctx, ls, u)
		return nil

	case *acp.UsageUpdate:
		now := time.Now()
		ls.lastUsed = now
		ls.markActivity(now)
		if used, ok := u.Used.Get(); ok {
			ls.usage.Input = int(used)
		}
		if meta, ok := u.Meta.Get(); ok {
			if tok, ok := ogmaTokens(meta); ok {
				di := tok.Input - ls.tokensSeen.Input
				do := tok.Output - ls.tokensSeen.Output
				dcr := tok.CacheRead - ls.tokensSeen.CacheRead
				dcw := tok.CacheWrite - ls.tokensSeen.CacheWrite
				if di < 0 || do < 0 || dcr < 0 || dcw < 0 { // Ogma restarted and counts from zero
					di, do, dcr, dcw = tok.Input, tok.Output, tok.CacheRead, tok.CacheWrite
				}
				ls.turnTokens.Input += di
				ls.turnTokens.Output += do
				ls.turnTokens.CacheRead += dcr
				ls.turnTokens.CacheWrite += dcw
				ls.tokensSeen = tok
				ls.haveTokens = true
			}
		}
		usage := ls.usage
		s.mu.Unlock()
		s.host.Stream(verstaID, proto.EventUsage, usage)
		return nil

	case *acp.SessionInfoUpdate:
		title, ok := u.Title.Get()
		s.mu.Unlock()
		// Ogma tells a session it has not named yet by a name of its own, which
		// must not keep the real one out, nor stay where it once did.
		const unnamed = "New session"
		if ok && title != "" && title != unnamed {
			named, err := s.opts.Store.ReplaceTitle(ctx, verstaID, "", title)
			if err == nil && !named {
				named, err = s.opts.Store.ReplaceTitle(ctx, verstaID, unnamed, title)
			}
			if err == nil && named {
				if x, err := s.host.Session(ctx, verstaID); err == nil {
					_ = s.host.Record(ctx, verstaID, proto.EventSession, s.host.SessionProto(ctx, x))
				}
			}
		}
		return nil

	case *acp.StateUpdate:
		if ls.resumed != nil {
			close(ls.resumed) // told by syncMCP's resume, not by a turn
			ls.resumed = nil
			s.mu.Unlock()
			return nil
		}
		switch st := u.Variant.(type) {
		case *acp.RunningStateUpdate:
			if ls.held {
				s.mu.Unlock()
				return nil
			}
			ls.running = true
			ls.seenRun = true
			ls.markActivity(time.Now())
			s.mu.Unlock()
			return nil
		case *acp.IdleStateUpdate:
			s.endTurnLocked(ctx, ls, st)
			return nil
		}
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	return nil
}

// toolCallLocked 把工具调用的进展变成开始、结束两个事件，重复的通知只算一次。
// 调用时持有 s.mu，由它负责释放：写记录可能很慢，不能一直占着锁。
func (s *Server) toolCallLocked(ctx context.Context, ls *liveSession, u *acp.ToolCallUpdate) {
	verstaID := ls.verstaID
	tc := ls.state.ToolCalls[u.ToolCallID]
	if tc == nil {
		s.mu.Unlock()
		return
	}
	name := ""
	if tc.Name != nil {
		name = *tc.Name
	}
	ended := tc.Status == acp.ToolCallStatusCompleted || tc.Status == acp.ToolCallStatusFailed
	if in, ok := ls.graphTaskLocked(tc, name); ok {
		// A task of a graph shows in the graph's row, not in one of its own.
		in.State = "run"
		if tc.Status == acp.ToolCallStatusCompleted {
			in.State = "done"
		} else if ended {
			in.State = "fail"
		}
		tell := !ls.endedTC[tc.ID] && (ended || !ls.startedTC[tc.ID])
		ls.startedTC[tc.ID] = true
		ls.endedTC[tc.ID] = ended
		s.mu.Unlock()
		if tell {
			s.host.Stream(verstaID, proto.EventTaskState, in)
		}
		return
	}
	normName, normArgs := normalizeTool(mcpToolName(name, ls.mcp.names), tc.RawInput)
	call := proto.ToolCall{ID: string(tc.ID), Name: normName, Args: normArgs}

	startedNow := !ls.startedTC[tc.ID]
	var preMsg *proto.Message
	if startedNow {
		ls.startedTC[tc.ID] = true
		parts := flushAssistantParts(ls)
		parts = append(parts, proto.Part{ToolCall: &call})
		preMsg = &proto.Message{Role: proto.Assistant, Parts: parts}
	}
	endedNow := ended && !ls.endedTC[tc.ID]
	var endRes *proto.ToolResult
	var endDiff string
	if endedNow {
		ls.endedTC[tc.ID] = true
		content, diff := extractToolContent(tc.Content)
		endDiff = diff
		exitCode, processExited := extractToolOutcomeMeta(tc.RawOutput, tc.Meta)
		endRes = &proto.ToolResult{
			CallID:        string(tc.ID),
			Name:          normName,
			Content:       content,
			IsError:       tc.Status == acp.ToolCallStatusFailed,
			ExitCode:      exitCode,
			ProcessExited: processExited,
		}
	}
	s.mu.Unlock()

	if preMsg != nil {
		_ = s.host.Record(ctx, verstaID, proto.EventMessage, *preMsg)
		s.host.Stream(verstaID, proto.EventToolStart, proto.ToolEvent{Call: call})
	}
	if endRes != nil {
		s.host.Stream(verstaID, proto.EventToolEnd, proto.ToolEvent{Call: call, Result: endRes, Diff: endDiff})
		_ = s.host.Record(ctx, verstaID, proto.EventMessage, proto.Message{
			Role:  proto.User,
			Parts: []proto.Part{{ToolResult: endRes}},
		})
	}
}

// endTurnLocked 在 Ogma 回到 idle 时收尾：写下最后的回复和 turn.end，再放行队列。
// 顺序不能变，下一轮的 turn.start 必须排在这一轮的 turn.end 之后。
// 和 toolCallLocked 一样，由它释放 s.mu。
func (s *Server) endTurnLocked(ctx context.Context, ls *liveSession, st *acp.IdleStateUpdate) {
	verstaID := ls.verstaID
	if ls.held {
		s.mu.Unlock()
		return
	}
	wasRunning := ls.running || ls.seenRun
	if wasRunning && (st.Error != nil || (st.StopReason != nil && (*st.StopReason == acp.StopReasonCancelled || *st.StopReason == acp.StopReasonError))) {
		ls.pauseQueueLocked()
	}
	ls.running = false
	ls.seenRun = false
	parts := flushAssistantParts(ls)
	usage := ls.usage
	if ls.haveTokens {
		// What the turn spent, not how full the context is.
		usage = ls.turnTokens
	}
	ogmaID := ls.ogmaID
	s.mu.Unlock()
	if !wasRunning {
		return
	}
	if len(parts) > 0 {
		_ = s.host.Record(ctx, verstaID, proto.EventMessage, proto.Message{Role: proto.Assistant, Parts: parts})
	}
	end := proto.TurnEnd{Usage: usage}
	pauseKind := "turn_ended"
	pauseReason := ""
	if st.StopReason != nil {
		end.StopReason = string(*st.StopReason)
		switch *st.StopReason {
		case acp.StopReasonCancelled:
			end.Stopped = true
			pauseKind = "cancelled"
			pauseReason = "turn cancelled"
		case acp.StopReasonMaxTurnRequests:
			end.Limit = true
			pauseKind = "step_limit"
			pauseReason = "reached maximum turn requests"
		case acp.StopReasonMaxTokens:
			pauseKind = "max_tokens"
			pauseReason = "reached maximum token limit"
		case acp.StopReasonRefusal:
			pauseKind = "refusal"
			pauseReason = "model refused to continue"
		case acp.StopReasonError:
			pauseKind = "error"
			if st.Error == nil {
				end.Error = "turn ended with error"
				pauseReason = end.Error
			}
		}
	}
	if st.Error != nil {
		end.Error = st.Error.Message
		pauseKind = "error"
		pauseReason = st.Error.Message
	}
	s.recordPlanPause(ctx, verstaID, pauseKind, pauseReason, s.lastTurnStartSeq(ctx, verstaID))
	_ = s.host.Record(ctx, verstaID, proto.EventTurnEnd, end)
	endedCleanly := !end.Stopped && !end.Limit && end.Error == "" && end.StopReason != string(acp.StopReasonRefusal) && end.StopReason != string(acp.StopReasonMaxTokens)
	if endedCleanly {
		go s.runStopHooks(verstaID)
	}
	s.drainNextQueued(ls, endedCleanly)
	if set, err := s.host.Settings(ctx); endedCleanly && err == nil && !set.NoSuggestions {
		go s.fetchSuggestion(verstaID, ogmaID)
	}
}

// extractToolOutcomeMeta extracts optional structured exitCode and processExited
// metadata when an ACP engine reports them. Absent values stay nil (fail-closed).
func extractToolOutcomeMeta(rawOutput json.RawMessage, meta acp.Meta) (*int, *bool) {
	var exitCode *int
	var processExited *bool
	parseMap := func(m map[string]any) {
		if m == nil {
			return
		}
		if exitCode == nil {
			for _, key := range []string{"exitCode", "exit_code"} {
				if v, ok := m[key].(float64); ok && float64(int(v)) == v {
					n := int(v)
					exitCode = &n
					break
				}
			}
		}
		if processExited == nil {
			for _, key := range []string{"processExited", "process_exited"} {
				if v, ok := m[key].(bool); ok {
					b := v
					processExited = &b
					break
				}
			}
		}
	}
	if len(rawOutput) > 0 {
		var m map[string]any
		if json.Unmarshal(rawOutput, &m) == nil {
			parseMap(m)
		}
	}
	if meta != nil {
		if ext, ok := meta[OgmaMetaKey].(map[string]any); ok {
			parseMap(ext)
		}
		parseMap(map[string]any(meta))
	}
	return exitCode, processExited
}

func flushAssistantParts(ls *liveSession) []proto.Part {
	var parts []proto.Part
	if ls.thinkBuf.Len() > 0 {
		parts = append(parts, proto.Part{Thinking: &proto.Thinking{Text: ls.thinkBuf.String()}})
		ls.thinkBuf.Reset()
	}
	if ls.textBuf.Len() > 0 {
		parts = append(parts, proto.Part{Text: ls.textBuf.String()})
		ls.textBuf.Reset()
	}
	return parts
}

// ownerLocked finds the session an Ogma session belongs to, itself or the
// one whose sub-agent it is, and what is known of its tool calls.
func (s *Server) ownerLocked(id acp.SessionID) (*liveSession, *state.Session) {
	if ls := s.byOgma[id]; ls != nil {
		return ls, ls.state
	}
	if link, ok := s.childParent[id]; ok {
		return link.parent, link.state
	}
	return nil, nil
}

// ogmaTokens reads the cumulative {input, output, cacheRead?, cacheWrite?}
// token counts Ogma puts in usage_update's _meta (docs/specs/acp-ogma-extensions.md in Ogma).
func ogmaTokens(meta acp.Meta) (proto.Usage, bool) {
	ext, _ := meta[OgmaMetaKey].(map[string]any)
	tok, _ := ext["tokens"].(map[string]any)
	i, iok := tok["input"].(float64)
	o, ook := tok["output"].(float64)
	if !iok || !ook || i < 0 || o < 0 {
		return proto.Usage{}, false
	}
	u := proto.Usage{Input: int(i), Output: int(o)}
	if cr, ok := tok["cacheRead"].(float64); ok && cr > 0 {
		u.CacheRead = int(cr)
	}
	if cw, ok := tok["cacheWrite"].(float64); ok && cw > 0 {
		u.CacheWrite = int(cw)
	}
	return u, true
}
