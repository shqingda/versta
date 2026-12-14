package ogma

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/shqingda/acp-go/acp"
)

// hooks 的命令由 Host 执行，这里只决定什么时候执行。
//
// 工具由 Ogma 执行，所以执行前后由它来问：PreToolUse 可以阻止，PostToolUse
// 可以给模型留话。每次都重新读设置，改完马上生效。

func (s *Server) runToolHooks(ctx context.Context, params json.RawMessage) (any, error) {
	var ask struct {
		SessionID acp.SessionID   `json:"sessionId"`
		Event     string          `json:"event"`
		Tool      string          `json:"tool"`
		Arguments json.RawMessage `json:"arguments"`
		Result    struct {
			Text    string `json:"text"`
			IsError bool   `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal(params, &ask); err != nil {
		return nil, err
	}
	s.mu.Lock()
	ls, _ := s.ownerLocked(ask.SessionID)
	if ls == nil {
		s.mu.Unlock()
		// 报错会让 Ogma 不执行这个工具，不能当成没有 hooks。
		return nil, fmt.Errorf("ogma: hooks for unknown session %s", ask.SessionID)
	}
	id, servers := ls.verstaID, ls.mcp.names
	s.mu.Unlock()
	x, err := s.host.Session(ctx, id)
	if err != nil {
		return nil, err
	}
	// hooks 按 Versta 的工具名和参数名来写，和对话里显示的一致。
	tool, args := normalizeTool(mcpToolName(ask.Tool, servers), ask.Arguments)

	answer := map[string]string{}
	switch ask.Event {
	case "tool.before":
		if reason := s.host.PreToolHooks(ctx, x, tool, args); reason != "" {
			answer["block"] = "Blocked by PreToolUse hook: " + reason
		}
	case "tool.after":
		if ask.Result.IsError {
			break
		}
		if note := s.host.PostToolHooks(ctx, x, tool, args, ask.Result.Text); note != "" {
			answer["note"] = "[PostToolUse hook]\n" + note
		}
	default:
		return nil, fmt.Errorf("ogma: unknown hook event %q", ask.Event)
	}
	return answer, nil
}

// runStopHooks 在后台执行，不挡住 Ogma 的后续通知和排队的下一条消息。
func (s *Server) runStopHooks(sessionID string) {
	ctx := context.Background()
	if x, err := s.host.Session(ctx, sessionID); err == nil {
		s.host.StopHooks(ctx, x)
	}
}
