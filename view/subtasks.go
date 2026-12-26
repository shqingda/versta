package view

import (
	"strings"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
)

// Sub-agents show as one list, whether the agent started them side by side
// or as a graph of tasks that wait for each other.

// maxNodeSteps is how many of a sub-agent's steps are shown, the last ones.
const maxNodeSteps = 50

func isAgent(e *client.Entry) bool {
	return e.Role == client.Tool && e.Text == "task" && len(e.Tasks) == 0
}

// agentsAt counts the sub-agents that es starts with, side by side.
func agentsAt(es []*client.Entry) int {
	n := 0
	for n < len(es) && isAgent(es[n]) && es[n].Turn == es[0].Turn {
		n++
	}
	return n
}

// agentsWork is one of them still running.
func agentsWork(es []*client.Entry) bool {
	for _, e := range es {
		if !e.Done {
			return true
		}
	}
	return false
}

// agents is the list of the sub-agents es.
func (t *transcript) agents(es []*client.Entry, parent string) Item {
	it := t.entry(es[0], parent)
	tc := &ToolCall{ToolCallID: es[0].CallID, Name: "run_tasks", Kind: KindOther, Status: ToolCompleted, Content: []ToolContent{}}
	if agentsWork(es) {
		tc.Status = ToolInProgress
	}
	for _, e := range es {
		n := TaskNode{ID: e.CallID, Description: firstLine(e.Detail), State: "done", Steps: t.nodeSteps(e.Steps)}
		switch {
		case !e.Done:
			n.State = "run"
		case e.Skipped || e.Stopped:
			n.State, n.Line = "skip", locales.ToolStopped()
			if e.Skipped {
				n.Line = locales.Skipped()
			}
		case e.Failed:
			n.State = "fail"
			n.Line = strings.TrimPrefix(firstLine(e.Output), "The sub-agent did not finish: ")
		default:
			n.Output = clip(e.Output, 40)
		}
		nodeTime(&n, e.Began, e.Ended)
		tc.Tasks = append(tc.Tasks, n)
	}
	it.Tool = tc
	return it
}

// graphNodes are the tasks of the graph e, and what each waits for.
func (t *transcript) graphNodes(e *client.Entry) []TaskNode {
	names, states := map[string]string{}, map[string]string{}
	for _, tk := range e.Tasks {
		names[tk.ID], states[tk.ID] = shorten(firstLine(tk.Description), 18), tk.State
	}
	var out []TaskNode
	for _, tk := range e.Tasks {
		n := TaskNode{ID: tk.ID, Description: firstLine(tk.Description), State: tk.State, Steps: t.nodeSteps(tk.Steps)}
		switch tk.State {
		case "":
			var after []string
			for _, id := range tk.After {
				if states[id] != "done" {
					after = append(after, names[id])
				}
			}
			n.Line = locales.TaskQueued()
			if len(after) > 0 {
				n.Line = locales.TaskWaits(strings.Join(after, locales.ListSeparator()))
			}
		case "skip":
			n.Line = locales.TaskNotRun()
			if name := names[tk.Reason]; name != "" {
				n.Line = locales.TaskNotRunAfter(name)
			}
		case "fail":
			n.Line = strings.TrimPrefix(firstLine(tk.Reason), "The sub-agent did not finish: ")
		case "done":
			n.Output = clip(tk.Output, 40)
		}
		nodeTime(&n, tk.Began, tk.Ended)
		out = append(out, n)
	}
	return out
}

// nodeTime tells how long a task runs or ran, as far as it was seen.
func nodeTime(n *TaskNode, began, ended time.Time) {
	switch {
	case began.IsZero():
	case n.State == "run":
		n.Since = began.UnixMilli()
	case ended.After(began):
		n.Took = clock(ended.Sub(began))
	}
}

// nodeSteps are the steps of a sub-agent, "读取 order.ts".
func (t *transcript) nodeSteps(steps []string) []string {
	steps = steps[max(0, len(steps)-maxNodeSteps):]
	out := make([]string, 0, len(steps))
	for _, step := range steps {
		name, detail, _ := strings.Cut(step, "\t")
		if t.c != nil && t.c.Current != nil && t.c.Current.Cwd != "" {
			detail = strings.TrimPrefix(detail, t.c.Current.Cwd+"/")
		}
		out = append(out, strings.TrimSpace(toolVerb(name)+" "+firstLine(detail)))
	}
	return out
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
