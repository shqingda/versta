package ogma

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/shqingda/versta/proto"
)

// endInterruptedTurns 给上次退出时还没结束的回合补上 turn.end。
// 会话是否在运行由记录推算，缺了这一条，重开后会一直显示“进行中”。
//
// 只在本进程第一次 Serve 时执行：重连时回合可能还在跑，不能当成中断。
func (s *Server) endInterruptedTurns(ctx context.Context) error {
	ids, err := s.opts.Store.OpenTurnSessions(ctx, proto.EventTurnStart, proto.EventTurnEnd)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.endInterruptedTurn(ctx, id); err != nil {
			return fmt.Errorf("session %s: %w", id, err)
		}
	}
	return nil
}

// endInterruptedTurn 先把没有结果的工具调用记为失败，再结束回合。
// 工具是否已经生效无从得知，所以只说没有完成，不重做。
func (s *Server) endInterruptedTurn(ctx context.Context, id string) error {
	log, err := s.opts.Store.Events(ctx, id, 0, 0, proto.EventMessage)
	if err != nil {
		return err
	}
	answered := map[string]bool{}
	var calls []proto.ToolCall
	for _, e := range log {
		var m proto.Message
		if err := json.Unmarshal(e.Data, &m); err != nil {
			return err
		}
		for _, p := range m.Parts {
			if p.ToolCall != nil {
				calls = append(calls, *p.ToolCall)
			}
			if p.ToolResult != nil {
				answered[p.ToolResult.CallID] = true
			}
		}
	}
	results := proto.Message{Role: proto.User}
	for _, c := range calls {
		if !answered[c.ID] {
			results.Parts = append(results.Parts, proto.Part{ToolResult: &proto.ToolResult{
				CallID: c.ID, Name: c.Name, Content: "Versta quit before this call finished.", IsError: true,
			}})
		}
	}
	if len(results.Parts) > 0 {
		if err := s.host.Record(ctx, id, proto.EventMessage, results); err != nil {
			return err
		}
	}
	return s.host.Record(ctx, id, proto.EventTurnEnd, proto.TurnEnd{Error: "Versta quit before the turn finished."})
}
