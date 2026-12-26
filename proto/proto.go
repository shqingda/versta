// Package proto is Versta's protocol between a client (the app, a test)
// and the kernel: JSON lines. A client sends commands; the kernel answers
// each with a response and streams events.
//
// Every session keeps a log of durable events numbered by Seq, which is
// also the session's revision. Streaming events (text as it is written)
// have Seq 0 and are not kept. A client that reconnects reads a snapshot,
// then the log after the revision it has.
package proto

import (
	"encoding/json"
	"fmt"
	"time"
)

// Version is the protocol version; initialize reports it.
const Version = 1

// MaxLine is the longest line either side sends.
const MaxLine = 16 << 20

// Command is a request from the client. ID names it, so that its receipt
// can be looked up when the response was lost.
type Command struct {
	ID     string          `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
	// Receipt asks to keep what becomes of the command, for receipt.get.
	// Commands that change something set it.
	Receipt bool `json:"receipt,omitempty"`
}

// Frame types.
const (
	FrameReady    = "ready"
	FrameResponse = "response"
	FrameEvent    = "event"
)

// Frame is a line from the kernel.
type Frame struct {
	Type string `json:"type"`
	// ready
	Version  int    `json:"version,omitempty"`
	Instance string `json:"instance,omitempty"` // changes when the kernel restarts
	// Capabilities are what this kernel can do of AllCapabilities.
	Capabilities []Capability `json:"capabilities,omitempty"`
	// response
	ID     string          `json:"id,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *Error          `json:"error,omitempty"`
	// event
	Event *Event `json:"event,omitempty"`
	// Decoded holds an optional pre-decoded payload (e.g. *EventPage)
	// populated off the UI thread.
	Decoded any `json:"-"`
}

// Capability is something a kernel may be unable to do; the client offers
// the user only what its kernel can.
type Capability string

const (
	CanSteer   Capability = "steer"   // send a prompt into the running turn
	CanCompact Capability = "compact" // sum up the conversation on request
	CanFork    Capability = "fork"
	CanRetitle Capability = "retitle"
	CanSideAsk Capability = "side"    // answer a side question
	CanShell   Capability = "shell"   // run the user's !command in the session
	CanRevert  Capability = "revert"  // take back and redo a turn's changes
	CanSuggest Capability = "suggest" // offer the next prompt after a turn
)

// AllCapabilities is every capability there is.
func AllCapabilities() []Capability {
	return []Capability{CanSteer, CanCompact, CanFork, CanRetitle, CanSideAsk, CanShell, CanRevert, CanSuggest}
}

// Error is a failed command.
type Error struct {
	Code    string `json:"code"` // bad_request, not_found, busy, internal
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Errorf makes an Error.
func Errorf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Methods.
const (
	MethodInitialize        = "initialize"       // → Hello
	MethodSessionCreate     = "session.create"   // SessionCreate → Session
	MethodSessionList       = "session.list"     // → []Session
	MethodSessionGet        = "session.get"      // SessionRef → Snapshot
	MethodSessionUpdate     = "session.update"   // SessionUpdate → Session
	MethodSessionDelete     = "session.delete"   // SessionRef → {}
	MethodSessionFlag       = "session.flag"     // SessionFlag → Session
	MethodSessionFork       = "session.fork"     // SessionRef → Session
	MethodSessionRetitle    = "session.retitle"  // SessionRef → Session
	MethodPrompt            = "prompt"           // Prompt → PromptResult
	MethodSideAsk           = "side.ask"         // SideAsk → SideAskResult
	MethodSideCancel        = "side.cancel"      // SideCancel → {}
	MethodCancel            = "cancel"           // SessionRef → {}
	MethodJobStop           = "job.stop"         // JobRef → {}
	MethodEvents            = "events"           // EventsQuery → EventPage
	MethodApprovalRespond   = "approval.respond" // ApprovalAnswer → {}
	MethodQuota             = "accounts.quota"   // AccountRef → AccountQuota
	MethodAccounts          = "accounts.list"    // → []Account
	MethodProviders         = "providers.list"   // → []Provider
	MethodContextUsage      = "context.usage"    // SessionRef → ContextUsage
	MethodModels            = "models.list"      // ModelsQuery → []Model
	MethodReceipt           = "receipt.get"      // ReceiptRef → Receipt
	MethodOutcomeRecord     = "outcome.record"   // OutcomeNote → {}; writes one notice, never resends the command
	MethodPreviewOpen       = "preview.open"     // PreviewRequest → PreviewSnapshot
	MethodPageAnswer        = "page.answer"      // PageAnswer → {}
	MethodPreviewState      = "preview.state"    // {} → PreviewSnapshot
	MethodAutomationHistory = "automation.history"
	MethodAutomationList    = "automation.list"   // {} → AutomationList
	MethodAutomationUpsert  = "automation.upsert" // Automation → Automation
	MethodAutomationDelete  = "automation.delete" // AutomationID → {}
	MethodAutomationRun     = "automation.run"    // AutomationID → Automation
	MethodHooksList         = "hooks.list"        // HooksQuery → HooksList
	MethodHooksSave         = "hooks.save"        // HooksSave → HooksList
	MethodHooksTrust        = "hooks.trust"       // HookTrust → HooksList
	MethodPluginList        = "plugin.list"       // HooksQuery → PluginList
	MethodPluginInstall     = "plugin.install"    // PluginInstall → PluginList
	MethodPluginToggle      = "plugin.toggle"     // PluginToggle → PluginList
	MethodPluginRemove      = "plugin.remove"     // PluginRemove → PluginList
)

// Hello answers initialize.
type Hello struct {
	ReceiptAck bool      `json:"receiptAck,omitempty"`
	Unseen     []Receipt `json:"unseen,omitempty"`
	Version    int       `json:"version"`
	Instance   string    `json:"instance"`
}

// EventsQuery reads a session's log after a revision.
type EventsQuery struct {
	SessionID string `json:"sessionId"`
	After     int64  `json:"after"`
	Limit     int    `json:"limit,omitempty"` // 500 when zero
	// --- 任务4 ---
	Before int64 `json:"before,omitempty"`
}

// EventPage is part of a log.
type EventPage struct {
	Events []Event `json:"events"`
	More   bool    `json:"more"`
}

// Event is something that happened in a session.
type Event struct {
	SessionID string          `json:"sessionId"`
	Seq       int64           `json:"seq,omitempty"` // 0 for streaming events
	Type      string          `json:"type"`
	Data      json.RawMessage `json:"data,omitempty"`
	At        time.Time       `json:"at"`
}

// Event types. Durable ones are kept in the log.
const (
	EventSession          = "session.updated"   // durable; Session
	EventTurnStart        = "turn.start"        // durable; TurnStart
	EventTurnEnd          = "turn.end"          // durable; TurnEnd
	EventSuggestion       = "turn.suggestion"   // live; Suggestion
	EventSideChunk        = "side.chunk"        // live; SideChunk
	EventPageAsk          = "page.ask"          // live; PageAsk
	EventMessage          = "message"           // durable; Message
	EventApprovalRequest  = "approval.request"  // durable; Approval
	EventApprovalResolved = "approval.resolved" // durable; ApprovalAnswer
	EventTextDelta        = "text.delta"        // Delta
	EventThinkingDelta    = "thinking.delta"    // Delta
	EventToolStart        = "tool.start"        // ToolEvent
	EventToolEnd          = "tool.end"          // ToolEvent
	EventRetry            = "retry"             // Retry
	EventUsage            = "usage"             // Usage of one request
	EventToolOutput       = "tool.output"       // live; ToolOutput of a running command
	EventJobs             = "jobs"              // live; []Job, all of the session's
)

// ReceiptRef names a command.
const MethodReceiptAck = "receipt.ack"

type ReceiptRef struct {
	ID string `json:"id"`
}

// Receipt says what became of a command.
type Receipt struct {
	ID     string `json:"id"`
	Method string `json:"method"`
	Status string `json:"status"` // accepted, completed, failed, unknown
	Error  string `json:"error,omitempty"`
}
