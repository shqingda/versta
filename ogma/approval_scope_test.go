package ogma

import (
	"context"
	"testing"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

func TestStaleApprovalCannotConsumeRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	p := &pendingApproval{sessionID: "first", request: ctx}
	s := &Server{approvals: map[string]*pendingApproval{"a": p}}
	ans := proto.ApprovalAnswer{SessionID: "other", ApprovalID: "a", Allow: true, Forever: true}
	if err := s.answerApproval(t.Context(), ans); err == nil || s.approvals["a"] != p {
		t.Fatal("a different session consumed the approval")
	}
	cancel()
	ans.SessionID = "first"
	if err := s.answerApproval(t.Context(), ans); err == nil || s.approvals["a"] != p {
		t.Fatal("cancelled request granted permission")
	}
}

func TestMCPGrantsFollowEndpointAcrossNumberChanges(t *testing.T) {
	cfg := sentMCP{names: []string{"where am i"}, config: `[{"Name":"where am i","Command":"where"}]`}
	call := func(name string) host.Call {
		tool := mcpToolName(name, cfg.names)
		return host.Call{Project: "/tmp/demo", Tool: tool, Args: []byte("{}"), Service: cfg.service(tool)}
	}
	grant := host.RuleFor(call("mcp2_where_am_i_folder"))
	if !host.RuleAllows(grant, call("mcp3_where_am_i_folder")) {
		t.Fatal("stable endpoint was not recognized")
	}
	cfg.config = `[{"Name":"where am i","Command":"elsewhere"}]`
	if host.RuleAllows(grant, call("mcp3_where_am_i_folder")) {
		t.Fatal("grant followed a changed server")
	}
}
