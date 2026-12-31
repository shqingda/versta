package ogma

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// 审批和提问。登记之后一直等到三件事之一：用户回答、这一轮被取消、进程退出。
// 谁从 s.approvals 里取走它，谁负责给出唯一的一次回答。

type pendingApproval struct {
	request   context.Context
	external  chan proto.ApprovalAnswer
	sessionID string
	approval  proto.Approval
	permOpts  []acp.PermissionOption
	permCh    chan *acp.RequestPermissionResponse
	answerCh  chan proto.ApprovalAnswer // a question's; Text "" without Allow skips it
}

func (s *Server) answerApproval(ctx context.Context, ans proto.ApprovalAnswer) error {
	s.mu.Lock()
	p, ok := s.approvals[ans.ApprovalID]
	if ok && (p.sessionID != ans.SessionID || ctx.Err() != nil || (p.request != nil && p.request.Err() != nil)) {
		ok = false
	}
	if ok {
		delete(s.approvals, ans.ApprovalID)
	}
	s.mu.Unlock()
	if !ok {
		return proto.Errorf("not_found", "no pending approval %s", ans.ApprovalID)
	}
	// A command the user changed is allowed this once: the rule was for the
	// one asked about.
	if ans.Command != "" && ans.Command != p.approval.Command {
		ans.Always, ans.Forever = false, false
	}
	if p.permCh != nil && p.approval.Rule == nil {
		ans.Always, ans.Forever = false, false
	}
	if r := p.approval.Rule; r != nil && ans.Allow {
		if ans.Forever {
			s.host.AddRule(ctx, *r)
		} else if ans.Always {
			s.mu.Lock()
			s.rules[p.sessionID] = append(s.rules[p.sessionID], *r)
			s.mu.Unlock()
		}
	}
	_ = s.host.Record(ctx, p.sessionID, proto.EventApprovalResolved, ans)
	if p.external != nil {
		// It runs the command as it asked, or not at all.
		ans.Allow = ans.Allow && (ans.Command == "" || ans.Command == p.approval.Command)
		p.external <- ans
	} else if p.permCh != nil {
		// Versta checks the project and exact arguments on every reuse. Do
		// not create a second, less restrictive grant inside the kernel.
		ans.Always, ans.Forever = false, false
		p.permCh <- buildPermissionResponse(p.permOpts, ans)
	} else if p.answerCh != nil {
		p.answerCh <- ans
	}
	return nil
}

func (s *Server) cancelAllApprovals(recordResolved bool) {
	why := ""
	if recordResolved {
		why = "Ogma process exited"
	}
	s.dropApprovals(func(*pendingApproval) bool { return true }, why)
}

// dropApprovals answers the approvals that match with a cancellation; the
// log tells why, unless that is "".
func (s *Server) dropApprovals(match func(*pendingApproval) bool, why string) {
	dropped := map[string]*pendingApproval{}
	s.mu.Lock()
	for id, p := range s.approvals {
		if match(p) {
			dropped[id] = p
			delete(s.approvals, id)
		}
	}
	s.mu.Unlock()
	for id, p := range dropped {
		if why != "" {
			_ = s.host.Record(context.Background(), p.sessionID, proto.EventApprovalResolved, proto.ApprovalAnswer{
				SessionID: p.sessionID, ApprovalID: id, Text: why,
			})
		}
		// Each channel has room for its one answer.
		if p.external != nil {
			p.external <- proto.ApprovalAnswer{}
		} else if p.permCh != nil {
			p.permCh <- acp.CancelledOutcome()
		} else if p.answerCh != nil {
			close(p.answerCh)
		}
	}
}

func (s *Server) RequestPermission(ctx context.Context, req *acp.RequestPermissionRequest) (*acp.RequestPermissionResponse, error) {
	s.mu.Lock()
	ls, calls := s.ownerLocked(req.SessionID)
	if ls == nil {
		s.mu.Unlock()
		return acp.CancelledOutcome(), nil
	}
	var tc *state.ToolCall
	if req.Subject != nil {
		switch sub := req.Subject.Variant.(type) {
		case *acp.ToolCallPermissionSubject:
			tc = calls.ToolCalls[sub.ToolCall.ToolCallID]
		case *acp.CommandPermissionSubject:
			if sub.ToolCallID != nil {
				tc = calls.ToolCalls[*sub.ToolCallID]
			}
		}
	}
	id := host.NewID()
	approval := approvalFromPermission(id, req, tc)
	approval.Tool = mcpToolName(approval.Tool, ls.mcp.names)
	approval.Task = s.taskOfLocked(req.SessionID)
	cwd := ls.cwd
	// Ogma offers to allow for good only what it does not have to ask about
	// each time, as it must outside the sandbox; rules cover nothing else.
	if findOption(req.Options, acp.PermissionOptionKindAllowAlways) != "" {
		call := ruleCall(approval)
		call.Project = cwd
		call.Service = ls.mcp.service(call.Tool)
		if rule := host.RuleFor(call); rule.Operation != "" {
			approval.Rule = &rule
		}
		allowed := func(r proto.Rule) bool { return host.RuleAllows(r, call) }
		if slices.ContainsFunc(s.rules[ls.verstaID], allowed) {
			s.mu.Unlock()
			return buildPermissionResponse(req.Options, proto.ApprovalAnswer{Allow: true}), nil
		}
		s.mu.Unlock()
		if set, err := s.host.Settings(ctx); err == nil && slices.ContainsFunc(set.Rules, allowed) {
			return buildPermissionResponse(req.Options, proto.ApprovalAnswer{Allow: true}), nil
		}
		s.mu.Lock()
	}
	if approval.Tool == "edit_file" {
		s.mu.Unlock()
		approval.Args = locateEdits(cwd, approval.Args)
		s.mu.Lock()
	}
	ch := make(chan *acp.RequestPermissionResponse, 1)
	s.approvals[id] = &pendingApproval{
		request:   ctx,
		sessionID: ls.verstaID,
		approval:  approval,
		permOpts:  req.Options,
		permCh:    ch,
	}
	verstaID := ls.verstaID
	s.mu.Unlock()
	return awaitAnswer(ctx, s, verstaID, approval, ch, acp.CancelledOutcome())
}

// ruleCall is what rules look at in what an approval asks for.
func ruleCall(a proto.Approval) host.Call {
	c := host.Call{Tool: a.Tool, Exec: a.Command != "", Command: a.Command, Args: a.Args}
	var args struct {
		Unrestricted bool `json:"unrestricted"`
	}
	_ = json.Unmarshal(a.Args, &args)
	c.Unrestricted = args.Unrestricted
	return c
}

func (s *Server) CreateElicitation(ctx context.Context, req *acp.CreateElicitationRequest) (*acp.CreateElicitationResponse, error) {
	form, ok := req.Variant.(*acp.ElicitationFormMode)
	if !ok || form.SessionID == nil {
		return &acp.CreateElicitationResponse{Action: acp.ElicitationActionDecline}, nil
	}
	s.mu.Lock()
	ls, _ := s.ownerLocked(*form.SessionID)
	s.mu.Unlock()
	cancelled := &acp.CreateElicitationResponse{Action: acp.ElicitationActionCancel}
	if ls == nil {
		return cancelled, nil
	}
	// One question at a time: each has its own choices.
	content := map[string]acp.ElicitationContentValue{}
	for _, q := range formQuestions(form) {
		approval := q.approval
		approval.ID = host.NewID()
		ch := make(chan proto.ApprovalAnswer, 1)
		s.mu.Lock()
		s.approvals[approval.ID] = &pendingApproval{request: ctx, sessionID: ls.verstaID, approval: approval, answerCh: ch}
		s.mu.Unlock()
		ans, err := awaitAnswer(ctx, s, ls.verstaID, approval, ch, proto.ApprovalAnswer{})
		switch {
		case err != nil:
			return cancelled, err
		case ans.ApprovalID == "": // dropped, not answered
			return cancelled, nil
		case !ans.Allow:
			return &acp.CreateElicitationResponse{Action: acp.ElicitationActionDecline}, nil
		}
		content[q.key] = strings.TrimSpace(ans.Text)
	}
	return &acp.CreateElicitationResponse{Action: acp.ElicitationActionAccept, Content: content}, nil
}

// awaitAnswer 记下请求并等回答，调用前已登记到 s.approvals。
// 这一轮先被取消时，由自己把它取走并记为取消，页面上的卡片才会消失；
// 如果已被别处取走，对方会记录结果，这里不再重复。
func awaitAnswer[T any](ctx context.Context, s *Server, sessionID string, a proto.Approval, answered <-chan T, cancelled T) (T, error) {
	_ = s.host.Record(ctx, sessionID, proto.EventApprovalRequest, a)
	select {
	case resp := <-answered:
		return resp, nil
	case <-ctx.Done():
		s.mu.Lock()
		_, stillPending := s.approvals[a.ID]
		delete(s.approvals, a.ID)
		s.mu.Unlock()
		if stillPending {
			_ = s.host.Record(context.Background(), sessionID, proto.EventApprovalResolved, proto.ApprovalAnswer{
				SessionID:  sessionID,
				ApprovalID: a.ID,
				Text:       "cancelled",
			})
		}
		return cancelled, ctx.Err()
	}
}

// locateEdits adds to an edit's arguments the line each text to replace
// starts at, where the file has it just once, for the user to see.
func locateEdits(cwd string, raw json.RawMessage) json.RawMessage {
	var args map[string]any
	if json.Unmarshal(raw, &args) != nil {
		return raw
	}
	path, _ := args["path"].(string)
	if path == "" {
		return raw
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 2<<20 {
		return raw
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return raw
	}
	text := string(b)
	locate := func(e map[string]any) {
		old, _ := e["old_text"].(string)
		if old == "" {
			old, _ = e["oldText"].(string)
		}
		if old == "" || strings.Count(text, old) != 1 {
			return
		}
		e["line"] = 1 + strings.Count(text[:strings.Index(text, old)], "\n")
	}
	locate(args)
	list, _ := args["edits"].([]any)
	for _, e := range list {
		if e, ok := e.(map[string]any); ok {
			locate(e)
		}
	}
	out, err := json.Marshal(args)
	if err != nil {
		return raw
	}
	return out
}
