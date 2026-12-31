// Package client is the app's state for one kernel connection and one
// workspace, built only from frames the kernel sent. It knows nothing of
// windows: the app calls it on the main thread and sends the commands it
// returns, once each, in order.
//
// The contract:
//   - frames are applied in wire order;
//   - a session's state is rebuilt from its log: session.get gives the
//     session and its queued prompts, events (paged) give the rest;
//   - durable events already applied (seq ≤ cursor) are ignored, and a gap
//     reads the log again from the cursor;
//   - events that arrive while the log is read are buffered (at most 256)
//     and applied after it if newer;
//   - a command left unanswered by a disconnect is unknown, never resent;
//     after reconnecting, receipt.get says what became of it;
//   - the kernel handles commands concurrently and may answer out of order,
//     so a command that depends on another is sent only once that one has
//     been answered.
package client

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/proto"
)

// Phase is where the connection stands.
type Phase int

const (
	Starting    Phase = iota // kernel launched, no ready frame yet
	Handshaking              // initialize and the session list in flight
	Syncing                  // a session's log is being read
	Ready                    // in step with the kernel; commands may be sent
	Disconnected
)

func (p Phase) String() string {
	return [...]string{"Starting", "Connecting", "Syncing", "Ready", "Disconnected"}[p]
}

// Role of a transcript entry.
type Role string

const (
	User      Role = "user"
	Assistant Role = "assistant"
	Tool      Role = "tool"
	Notice    Role = "notice"
	Thinking  Role = "thinking" // reasoning the model showed
)

// Entry is one row of the transcript.
type Entry struct {
	Key    int   // stable list key
	Seq    int64 // event of a stored message; 0 for live rows
	Role   Role
	Text   string
	Images []proto.Image // a user message's
	Detail string        // a tool call's arguments, summarized
	// Steps are the tool calls a running task's sub-agent made, as
	// "name\tdetail"; only while it runs.
	Steps []string
	// Tasks are a run_tasks call's tasks, as its arguments give them.
	Tasks  []*GraphTask
	Output string // a tool call's result
	// Tail is the end of what a running command said so far.
	Tail   string
	Done   bool
	CallID string
	Failed bool
	// Skipped is a call the user declined, which did not run.
	Skipped bool
	// Stopped is a call the turn ended without a result for.
	Stopped bool
	// Note is what a notice is about: "fail", "turn_fail", "fallback", "retry",
	// "stop", "limit" (the turn ran out of steps) or "compact".
	Note string
	Args json.RawMessage // a tool call's original arguments
	Turn int             // index in Client.Turns of the turn it is in; -1 before any
	// Typed is a command the user ran themselves (!command), in no turn.
	Typed bool
	// Took is how long a thinking entry streamed, 0 when it was read
	// from the log.
	Took time.Duration
	at   time.Time // when a streaming thinking entry started
	// Began is when a tool call started, as its event says.
	Began time.Time
	// Ended is when its result came, for a call seen running.
	Ended time.Time
}

// ResolvedSend records the reconnect receipt outcome of an interrupted send
// mutation so the UI can clear a confirmed prompt snapshot without duplicating
// it, or preserve an unconfirmed/failed one for explicit user recovery.
type ResolvedSend struct {
	ID        string
	SessionID string
	Method    string
	Status    string // "completed", "failed", "unknown", "accepted"
	Text      string
	Error     string
}

// Turn is one turn of the current session, as its log tells it.
type Turn struct {
	Seq          int64 // of its turn.start event, as proto.ChangeTurn.TurnSeq
	Start, End   time.Time
	LastActivity time.Time
	Done         bool
	StopReason   string
	MissingEnd   bool
	Usage        proto.Usage
}

const (
	maxBuffered = 256
	pageSize    = 500
)

// Client 是一个工作区在一条内核连接上的全部状态。字段按“什么时候作废”分组，
// 内嵌进来，所以使用方仍写 c.Busy、c.Plan。新增字段时先想清楚它跟着谁一起清空。
type Client struct {
	// Commits counts, by session, the commits made from here: the message
	// being written was for the last one.
	Commits map[string]int

	connection
	sessionState
	planState
	sideState
	catalog

	Cwd       string
	Watching  bool            // follow the sessions, opening and making none
	Sessions  []proto.Session // all of them, newest first
	Worktrees *proto.WorktreeReview
	// Marks is what the list shows by sessions other than Current: "run",
	// "wait", "unread" or "fail".
	Marks map[string]string
	// Jobs are the background commands of each session that has some.
	Jobs map[string][]proto.Job
	// Asked is the approval a session asked for last, of any session, while
	// it waits.
	Asked map[string]proto.Approval
	// Said is the last thing the agent said in a session's latest turn, of
	// those seen since this client connected: a notification shows it.
	Said map[string]string

	// 草稿不随会话一起清空：新会话读回来之前，输入框仍要有内容可显示。
	//
	// Draft is what the user was writing to the current session when it
	// was last left, as the kernel kept it.
	Draft string
	// Redrafts counts the times Draft was replaced for the user, who may
	// be looking at the session it belongs to.
	Redrafts int
	redraft  string // the Draft once the session is read again

	// 改动和工作区有各自的初始值，由 resetTranscript 一并重置。
	Changes   Changes
	Workspace Workspace

	Automations      *proto.AutomationList
	AutomationAlerts []proto.Automation
	// PageAsks are what agents asked for in their pages, for the window to do.
	PageAsks     []proto.PageAsk
	HistoryQuery proto.AutomationQuery
	TaskHistory  *proto.AutomationHistory
	historyRev   uint64
	TaskSessions map[string]bool
	// Hits are the messages matching HitsFor, nil before an answer.
	Hits      []proto.SearchHit
	HitsFor   string
	searching string // the query last sent

	nextKey int // 重建记录后仍继续递增，列表的 key 才不会重复
}

// connection 是连接和命令回执。断线时由 Disconnected 处理：
// 没等到回应的修改转入 Unknown，重连后再查回执，绝不重发。
type connection struct {
	Phase    Phase
	Err      string
	Instance string
	// Missing are the capabilities the kernel last connected to lacks.
	Missing       []proto.Capability
	Unknown       []Unknown
	ResolvedSends []ResolvedSend

	draftVersions map[string]string
	ackReceipts   bool
	launch        string
	nextCmd       int
	told          []string // ids TakeTold returns
	pending       map[string]*pending
	want          string // session to show on (re)connect
	decoded       any
}

// sessionState 属于当前打开的会话，换会话或重读记录时整组清空。
type sessionState struct {
	Current *proto.Session
	Entries []*Entry
	Turns   []Turn // of the current session, oldest first
	Busy    bool
	Queued  []proto.Queued // prompts waiting while the turn runs

	Approvals []proto.Approval // waiting for the user
	// Answering holds approvals whose answer is in flight.
	Answering   map[string]bool
	DraftImages []proto.Image
	// Suggestion is the post-reply follow-up prompt offered in the composer.
	Suggestion string

	Usage proto.Usage // of the current session's turns this connection saw end
	// LastInput is the input tokens of the turn's latest request this
	// connection saw: what of the context the session fills.
	LastInput int
	// Context is how full the current session's context is, nil until it is
	// read; the app asks while ContextStale is set.
	Context      *proto.ContextUsage
	ContextStale bool
	contextReq   string

	// Older is the log having events before the ones shown.
	Older, LoadingOlder bool
	olderRequest        string

	cursor           int64 // last durable event applied
	first            int64 // seq of the oldest of them
	trim             bool  // the next read starts mid-log
	snapshotSync     bool
	snapshotRunning  bool
	snapshotActivity time.Time
	snapshotRevision int64
	buffer           []proto.Event
	overflow         bool
	// afterSync 在记录读完后执行一次，例如重试时要等回退后的记录到齐再发送。
	afterSync func() []proto.Command

	streaming *Entry
	thinking  *Entry // the thinking entry streaming in
	thought   *Entry // the streamed thinking entry its message has not yet sent whole
	// streamBuf and thinkBuf gather the deltas of streaming and thinking,
	// whose Text they hand out, so that a long reply is not copied whole
	// for each delta.
	streamBuf, thinkBuf strings.Builder
}

// planState 是当前会话的计划。planDirty 表示该重读；
// planReq 记住最后一次请求，迟到的旧回应据此丢弃。
type planState struct {
	Plan            *proto.Plan
	PlanPending     bool
	planPendingTurn bool
	PlanStop        string
	planReq         string
	planDirty       bool
}

// sideState is the ephemeral /btw side question (read-only, never persisted).
// 它跟着提问时的会话，重读同一会话不会清掉，所以不在 sessionState 里。
type sideState struct {
	SideSession  string
	SideID       string
	SideQuestion string
	SideAnswer   string
	SideErr      string
	SidePending  bool
	sideSeq      int
}

// catalog 是账号、模型、设置和扩展，与打开哪个会话无关。断线后仍保留（登录过程 SignIn 除外），重连时重新读取。
type catalog struct {
	// Accounts is nil until they are read, or AccountsErr says why not.
	Accounts    []proto.Account
	AccountsErr string
	// Providers are what an account can be added from.
	Providers        []proto.Provider
	SignIn           *SignIn
	quotaReq         map[string]string
	accountEpoch     uint64
	QuotaInvalidated func(string)
	EngineQuotas     map[string]*proto.AccountQuota
	// SignedOut are the external agents ("engine:codex") that need a sign-in.
	SignedOut map[string]bool
	// QuotaRead, when set, hears each good quota reading, to keep it.
	QuotaRead func(id string, q proto.AccountQuota)

	Settings *proto.Settings // of new sessions, once read
	// settingsRev counts saves of Settings, so a late answer is not kept.
	settingsRev int

	Models []proto.Model // of the account last asked about
	// ModelsFor is the account Models are of.
	ModelsFor string
	// ModelLists are the lists read since the app last took them, by
	// account: several may be on their way at once.
	ModelLists map[string][]proto.Model
	// ModelsFailed is the account whose models could not be read last.
	ModelsFailed string
	modelsReq    string

	// MCP is how the MCP servers are for the folder MCPFor, nil until
	// read.
	MCP     *proto.MCPList
	MCPFor  string
	Hooks   *proto.HooksList
	Plugins *proto.PluginList
}

// New returns a client for the workspace at cwd that has not connected
// yet. Command ids start with a random prefix, so that they stay unique
// across launches, as receipts require.
func New(cwd string) *Client {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return newClient(cwd, hex.EncodeToString(b))
}

func newClient(cwd, launch string) *Client {
	c := &Client{Cwd: cwd, Marks: map[string]string{}, Jobs: map[string][]proto.Job{}, Said: map[string]string{}, Asked: map[string]proto.Approval{}, EngineQuotas: map[string]*proto.AccountQuota{}}
	c.launch, c.pending = launch, map[string]*pending{}
	c.Answering = map[string]bool{}
	c.resetChanges()
	return c
}

// Can reports whether the kernel can do x. Until one connected, it is
// taken to.
func (c *Client) Can(x proto.Capability) bool {
	if slices.Contains(c.Missing, x) {
		return false
	}
	if c.Current != nil && c.Current.Engine != "" {
		switch x {
		case proto.CanCompact, proto.CanFork, proto.CanRetitle, proto.CanShell, proto.CanRevert:
			return true
		case proto.CanSteer:
			// Codex (turn/steer) and Grok (_x.ai/interject) take a prompt into
			// their running turn.
			return c.Current.Engine == "codex" || c.Current.Engine == "grok"
		default:
			return false
		}
	}
	return true
}

// CanAct reports whether commands that change things may be sent now.
func (c *Client) CanAct() bool { return c.Phase == Ready && c.Current != nil }

// CurrentReply returns the final assistant message of the last successful
// turn while it is still actionable. A prompt or rewind can be in flight
// before the turn or transcript changes.
func (c *Client) CurrentReply() *Entry {
	last := len(c.Turns) - 1
	if !c.CanAct() || c.Current.Archived || c.Busy || len(c.Approvals) != 0 || len(c.Queued) != 0 || last < 0 {
		return nil
	}
	for _, p := range c.pending {
		if p.method == proto.MethodRewind || p.method == proto.MethodPrompt && p.sessionID == c.Current.ID {
			return nil
		}
	}
	turn := c.Turns[last]
	if !turn.Done || turn.MissingEnd || turn.Seq <= 0 || turn.StopReason == "max_tokens" || turn.StopReason == "refusal" {
		return nil
	}
	for i := len(c.Entries) - 1; i >= 0; i-- {
		e := c.Entries[i]
		if e.Role == Notice {
			switch e.Note {
			case "stop", "limit", "turn_fail", "fail":
				return nil
			}
			continue
		}
		if e.Role == Assistant && e.Turn == last && e.Seq > turn.Seq && e.Done && !e.Failed && !e.Skipped && !e.Stopped {
			return e
		}
		break
	}
	return nil
}

func (c *Client) add(e *Entry) *Entry {
	c.nextKey++
	e.Key = c.nextKey
	e.Turn = len(c.Turns) - 1
	c.Entries = append(c.Entries, e)
	return e
}

func (c *Client) notice(note, format string, args ...any) {
	c.add(&Entry{Role: Notice, Note: note, Text: fmt.Sprintf(format, args...), Done: true})
}
