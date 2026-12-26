package ogma

import (
	"encoding/json"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/proto"
)

// Ogma runs each sub-agent as a session of its own and says neither which
// call started it nor, for a task graph, which of the tasks a call runs. Both
// are told from the words the sub-agent was given.

// subagentTask is what a call gives its sub-agent to do, "" for other calls.
func subagentTask(tc *state.ToolCall, name string) string {
	if name != "subagent" && name != "task" {
		return ""
	}
	var args struct{ Task, Prompt string }
	_ = json.Unmarshal(tc.RawInput, &args)
	return or(args.Task, args.Prompt)
}

func toolName(tc *state.ToolCall) string {
	if tc.Name == nil {
		return ""
	}
	return *tc.Name
}

// subagentCallLocked finds the running call that a new sub-agent with this
// task belongs to. Calls that have one already are left out.
func (s *Server) subagentCallLocked(ls *liveSession, task string) string {
	taken := map[string]bool{}
	for _, link := range s.childParent {
		if link.parent == ls && !link.nested {
			taken[link.callID] = true
		}
	}
	other := ""
	for id, tc := range ls.state.ToolCalls {
		given := subagentTask(tc, toolName(tc))
		if given == "" || tc.Status != acp.ToolCallStatusInProgress || taken[string(id)] {
			continue
		}
		if given == task {
			return string(id)
		}
		other = string(id)
	}
	return other
}

// resumingCallLocked is the running call that has the sub-agent go on, ""
// for none.
func (ls *liveSession) resumingCallLocked(child acp.SessionID) string {
	for id, tc := range ls.state.ToolCalls {
		if toolName(tc) != "subagent" || tc.Status != acp.ToolCallStatusInProgress {
			continue
		}
		var args struct{ Session acp.SessionID }
		if json.Unmarshal(tc.RawInput, &args) == nil && args.Session == child {
			return string(id)
		}
	}
	return ""
}

// graphTaskLocked is the task of a running graph that the call tc does.
func (ls *liveSession) graphTaskLocked(tc *state.ToolCall, name string) (proto.TaskState, bool) {
	if in, ok := ls.graphCalls[tc.ID]; ok {
		return in, true
	}
	given := subagentTask(tc, name)
	if given == "" || ls.startedTC[tc.ID] {
		return proto.TaskState{}, false
	}
	for id, graph := range ls.state.ToolCalls {
		if toolName(graph) != "task_graph" || graph.Status != acp.ToolCallStatusInProgress {
			continue
		}
		var args struct {
			Tasks []struct{ ID, Task string }
		}
		_ = json.Unmarshal(graph.RawInput, &args)
		for _, t := range args.Tasks {
			// Ogma adds what the tasks before it found.
			if !strings.HasPrefix(given, t.Task+"\nDependency results") {
				continue
			}
			in := proto.TaskState{CallID: string(id), Task: t.ID}
			if ls.graphHas(in) {
				continue // another task in the same words
			}
			if ls.graphCalls == nil {
				ls.graphCalls = map[acp.ToolCallID]proto.TaskState{}
			}
			ls.graphCalls[tc.ID] = in
			return in, true
		}
	}
	return proto.TaskState{}, false
}

func (ls *liveSession) graphHas(in proto.TaskState) bool {
	for _, other := range ls.graphCalls {
		if other == in {
			return true
		}
	}
	return false
}
