package proto

import (
	"encoding/json"
	"time"
)

// 一轮对话：提问、排队、流式增量、工具调用和审批。

// MethodShell runs a command the user typed (!command) in the session's
// folder, sandboxed as its mode says: ShellRun → {}. It holds the session
// as a turn does; prompts sent meanwhile wait for it. What it printed goes
// into the conversation for the model to read.
const MethodShell = "shell.run"

// ShellRun is a command line of the user's.
type ShellRun struct {
	SessionID string `json:"sessionId"`
	Command   string `json:"command"`
}

const (
	EventShellStart = "shell.start" // ShellRun, as it starts
	EventShell      = "shell"       // durable; Shell, once it ended
)

// Shell is a command of the user's and what it printed.
type Shell struct {
	Command string `json:"command"`
	Output  string `json:"output"`
	Stopped bool   `json:"stopped,omitempty"`
}

// Prompt sends the user's message. While a turn runs, it waits in the
// queue and starts the next turn once this one ends; one that steers
// joins the running turn instead, after its current tool calls.
type Prompt struct {
	SessionID string  `json:"sessionId"`
	Text      string  `json:"text"`
	Images    []Image `json:"images,omitempty"`
	Steer     bool    `json:"steer,omitempty"`
	// Compact summarizes the history now and runs no agent.
	Compact bool `json:"compact,omitempty"`
}

// PromptResult says what became of a prompt.
type PromptResult struct {
	Queued bool   `json:"queued"`       // waits in the running turn's queue
	ID     string `json:"id,omitempty"` // its Queued.ID
}

// SideAsk asks a quick read-only side question (/btw) against a session
// without interrupting its main turn or saving to its transcript.
type SideAsk struct {
	SessionID  string `json:"sessionId"`
	Text       string `json:"text"`
	QuestionID string `json:"questionId,omitempty"`
}

// SideCancel cancels an in-flight /btw side question for a session.
type SideCancel struct {
	SessionID string `json:"sessionId"`
}

// SideChunk streams a text fragment of a /btw side question answer.
type SideChunk struct {
	QuestionID string `json:"questionId,omitempty"`
	Text       string `json:"text"`
}

type SideAskResult struct {
	Answer string `json:"answer"`
}

// Queued is a prompt waiting while a turn runs.
type Queued struct {
	Paused     bool   `json:"paused,omitempty"`
	WaitingFor string `json:"waitingFor,omitempty"`
	ID         string `json:"id"`
	Text       string `json:"text"`
	Images     int    `json:"images,omitempty"`
	Steer      bool   `json:"steer,omitempty"` // joins the running turn
}

// MethodQueueEdit changes a waiting prompt: QueueEdit → {}.
const MethodQueueEdit = "queue.edit"

// QueueEdit supports remove, edit, steer and resume (all paused rows).
type QueueEdit struct {
	Text      string `json:"text,omitempty"`
	SessionID string `json:"sessionId"`
	ID        string `json:"id"`
	Action    string `json:"action"`
}

// EventQueue streams a session's queue each time it changes. When the
// turns stop, by the user or by an error, the prompts still waiting stay
// in it until the user sends or removes them.
const EventQueue = "queue"

// Queue is the data of EventQueue.
type Queue struct {
	Items []Queued `json:"items,omitempty"`
}

// TurnStart begins a turn.
type TurnStart struct {
	Text string `json:"text"`
}

// Suggestion is a short follow-up prompt offered after a turn ends.
type Suggestion struct {
	Text string `json:"text"`
}

// TurnEnd ends one. Error is empty for a turn that finished.
type TurnEnd struct {
	Usage      Usage  `json:"usage"`
	Stopped    bool   `json:"stopped,omitempty"`    // the user cancelled
	Limit      bool   `json:"limit,omitempty"`      // it ran out of steps
	StopReason string `json:"stopReason,omitempty"` // raw ACP/engine stop reason: end_turn, max_tokens, max_turn_requests, refusal, cancelled, error
	Error      string `json:"error,omitempty"`
}

// Delta is streamed text.
type Delta struct {
	Text string `json:"text"`
}

// ToolEvent brackets a tool call.
type ToolEvent struct {
	Call   ToolCall    `json:"call"`
	Result *ToolResult `json:"result,omitempty"`
	// Diff is an optional unified diff (git patch) reported by the kernel.
	Diff string `json:"diff,omitempty"`
}

// Retry says a request failed and is tried again.
type Retry struct {
	Attempt int    `json:"attempt"`
	Error   string `json:"error"`
	// DelayMS is how long is waited before it.
	DelayMS int64 `json:"delay_ms,omitempty"`
}

// Approval asks the user to allow a tool call.
type Approval struct {
	ID string `json:"id"`
	// CallID is the tool call it asks about.
	CallID  string          `json:"callId,omitempty"`
	Tool    string          `json:"tool"`
	Args    json.RawMessage `json:"args"`
	Kind    string          `json:"kind"` // read, write, exec
	Paths   []string        `json:"paths,omitempty"`
	Command string          `json:"command,omitempty"`
	Reason  string          `json:"reason"`
	// Task is what the sub-agent that asks was given to do, "" when the
	// session's own agent asks.
	Task string `json:"task,omitempty"`
	// Question, for Kind "question", is what the model asks the user,
	// with Options to pick from; the answer's Text replies.
	Question string   `json:"question,omitempty"`
	Options  []string `json:"options,omitempty"`
	// Apps, for Kind "computer", are the apps the agent asks to use.
	Apps []AppAccess `json:"apps,omitempty"`
	// Rule is what allowing it for the session, or always, lets run
	// unasked from then on.
	Rule *Rule `json:"rule,omitempty"`
}

// AppAccess is an app computer use asks for, and how much it may do
// there: "read" shows it, "click" clicks and scrolls, "full" does all.
type AppAccess struct {
	Name string `json:"name"`
	Tier string `json:"tier"`
}

// Rule binds a reusable grant to one project and one exact operation.
// Prefix is a display hint, never a matching criterion on its own.
type Rule struct {
	Project      string `json:"project,omitempty"`
	Operation    string `json:"operation,omitempty"`
	Tool         string `json:"tool"`
	Prefix       string `json:"prefix,omitempty"`
	Unrestricted bool   `json:"unrestricted,omitempty"`
}

// ApprovalAnswer is the user's answer. Always keeps the approval's rule
// for the rest of the session, Forever in the settings.
type ApprovalAnswer struct {
	SessionID  string `json:"sessionId"`
	ApprovalID string `json:"approvalId"`
	Allow      bool   `json:"allow"`
	Always     bool   `json:"always,omitempty"`
	Forever    bool   `json:"forever,omitempty"`
	// Text replies to a question, or says why a call was declined.
	Text string `json:"text,omitempty"`
	// Command is the command line the user changed it to before it ran.
	Command string `json:"command,omitempty"`
}

// EventTaskStep is a sub-agent starting a tool call, streamed for the
// task call that runs it; it is not recorded.
const EventTaskStep = "task.step"

type TaskStep struct {
	CallID string   `json:"callId"`
	Task   string   `json:"task,omitempty"` // a run_tasks task's id
	Call   ToolCall `json:"call"`
}

// EventTaskState is a run_tasks task changing state, streamed.
const EventTaskState = "task.state"

type TaskState struct {
	CallID string `json:"callId"`
	Task   string `json:"task"`
	State  string `json:"state"` // run, done, fail, skip
}

// ToolOutput is what a running call said since the last one.
type ToolOutput struct {
	CallID string `json:"callId"`
	Text   string `json:"text"`
}

// Job is a command the agent left running in the background.
type Job struct {
	ID      string    `json:"id"`
	Command string    `json:"command"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
	// ExitCode is nil for one that runs, was stopped or went unseen.
	ExitCode *int `json:"exitCode,omitempty"`
}

// Running says whether it still does.
func (j Job) Running() bool { return j.Ended.IsZero() }

// JobRef names a background command of a session.
type JobRef struct {
	SessionID string `json:"sessionId"`
	ID        string `json:"id"`
}
