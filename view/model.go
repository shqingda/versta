// Package view is Versta's view model: all of the app's state and the
// decisions about it, shown by a page that only renders it.
//
// The page and the core meet at one interface: the methods of Versta, which
// the page calls with what the user did, and one stream of Patches, which
// keep the page's copy of the View in step, by ID. The View is plain data,
// shaped after ACP v2 (messages and tool calls with IDs, structured diffs,
// permission requests with a title and a subject), so that the kernel can
// become an ACP agent without the page changing.
//
// The package knows nothing of windows or web pages: the app gives it a
// Host for what needs the desktop, and the function that sends patches.
package view

import (
	"bytes"
	"encoding/json"
	"slices"

	"github.com/shqingda/versta/proto"
)

// View is everything the page shows.
type View struct {
	Rev         int64               `json:"rev"`
	App         AppView             `json:"app"`
	Current     *CurrentView        `json:"current"`
	Composer    ComposerView        `json:"composer"`
	Sessions    []SessionRow        `json:"sessions"`
	Projects    []ProjectRow        `json:"projects"`
	Items       []Item              `json:"items"`
	Permissions []PermissionRequest `json:"permissions"`
	// Inspector is the panel beside the session, nil when shut; Changes are
	// its files.
	Inspector *InspectorView `json:"inspector"`
	Changes   []ChangedFile  `json:"changes"`
	// Palette is ⌘K, nil when shut.
	Palette *PaletteView `json:"palette"`
	// AutoPage is the scheduled tasks page, nil when it is not showing;
	// Automations are its rows.
	AutoPage    *AutomationsView `json:"autoPage"`
	Automations []AutomationRow  `json:"automations"`
	// Settings is the settings window's content, nil while it is shut.
	Settings *SettingsView `json:"settings"`
}

// Connection is where the link to the kernel stands.
type Connection string

const (
	ConnStarting     Connection = "starting"
	ConnSyncing      Connection = "syncing"
	ConnReady        Connection = "ready"
	ConnDisconnected Connection = "disconnected"
)

type LoginEntry struct {
	Providers []ProviderRow `json:"providers"`
	SignIn    *SignInView   `json:"signIn,omitempty"`
}

// AppView is the state of the app as a whole.
type AppView struct {
	Engines       []AgentOption `json:"engines,omitempty"`
	OpenApps      []OpenApp     `json:"openApps,omitempty"`
	DefaultEngine string        `json:"defaultEngine,omitempty"`
	LoginEntry    *LoginEntry   `json:"loginEntry,omitempty"`
	Control       string        `json:"control,omitempty"`
	ControlRev    int           `json:"controlRev,omitempty"`
	Connection    Connection    `json:"connection"`
	// Cwd is the folder new sessions start in.
	Cwd string `json:"cwd"`
	// Project is the name of Cwd.
	Project string `json:"project"`
	// Error is what went wrong with the user's last action, or the link.
	Error string `json:"error,omitempty"`
	// Filter is the project the sidebar shows, "" for all of them.
	Filter string `json:"filter,omitempty"`
	// ShowArchived lists archived sessions too.
	ShowArchived bool `json:"showArchived,omitempty"`
	// Missing are the kernel's capabilities it lacks, whose entries the
	// page hides: "steer", "fork", "retitle", "suggest" and others.
	Missing []proto.Capability `json:"missing,omitempty"`
	// Waiting counts the sessions waiting on the user.
	Waiting int `json:"waiting"`
	// Account names who is signed in, for the sidebar's footer.
	Account   string   `json:"account,omitempty"`
	AccountID string   `json:"accountId,omitempty"`
	Accounts  []Option `json:"accounts,omitempty"`
	// Plan is the account's plan, "Pro".
	Plan  string     `json:"plan,omitempty"`
	Quota *QuotaView `json:"quota,omitempty"`
	// Page is what the main window shows: "" a session, "automations".
	Page string `json:"page,omitempty"`
	// TextSize ("", "small", "large") and ReduceMotion are the settings
	// every window follows.
	TextSize       string  `json:"textSize,omitempty"`
	ReduceMotion   bool    `json:"reduceMotion,omitempty"`
	UndoArchive    string  `json:"undoArchive,omitempty"`
	UndoProject    string  `json:"undoProject,omitempty"` // the folder of a project just removed
	UndoLabel      string  `json:"undoLabel,omitempty"`
	SidebarWidth   float32 `json:"sidebarWidth,omitempty"`
	InspectorWidth float32 `json:"inspectorWidth,omitempty"`
	Overview       bool    `json:"overview,omitempty"` // the summary shows beside the session
	// ReturnKey is what Return does in the composer: "" sends, "newline"
	// breaks the line and ⌘↩ sends.
	ReturnKey   string `json:"returnKey,omitempty"`
	WindowTheme string `json:"windowTheme,omitempty"`
	// CodeTheme is the code colors: "", "github" or "none".
	CodeTheme string `json:"codeTheme,omitempty"`
	// Language is the UI language override: "" follows the system, "zh-Hans", or "en".
	Language string `json:"language,omitempty"`
	Accent   string `json:"accent,omitempty"`
}

// SessionState is how a session's turn stands, as ACP v2's state_update.
type SessionState string

const (
	StateIdle           SessionState = "idle"
	StateRunning        SessionState = "running"
	StateRequiresAction SessionState = "requires_action"
)

// SessionGroup is a section of the sidebar.
type SessionGroup string

const (
	GroupRunning  SessionGroup = "running"  // 运行中，或等你处理
	GroupRecent   SessionGroup = "recent"   // 最近
	GroupSnoozed  SessionGroup = "snoozed"  // 稍后
	GroupArchived SessionGroup = "archived" // 已归档
)

// SessionRow is a session in the sidebar, in the order shown: at work or
// waiting for the user, then recent, by project.
type SessionRow struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Project and Cwd are the name and folder of its project, also when it
	// works in a worktree of it.
	Project string       `json:"project"`
	Cwd     string       `json:"cwd"`
	State   SessionState `json:"state"`
	// Group is the sidebar section it is listed in.
	Group SessionGroup `json:"group"`
	// Waiting says what the session waits for the user to do: "等你允许".
	Waiting  string `json:"waiting,omitempty"`
	Unread   bool   `json:"unread,omitempty"`
	Failed   bool   `json:"failed,omitempty"`
	Pinned   bool   `json:"pinned,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	Selected bool   `json:"selected,omitempty"`
	// Worktree is the session's own working tree, for what deleting it keeps.
	Worktree string `json:"worktree,omitempty"`
	// Ago is how long ago it last changed, for the row: "3 分".
	Ago string `json:"ago"`
}

func (r SessionRow) key() string { return r.ID }

// ProjectRow is a project of the sidebar's filter.
type ProjectRow struct {
	Omitted  bool   `json:"omitted,omitempty"`
	Name     string `json:"name"`
	Cwd      string `json:"cwd"`
	Sessions int    `json:"sessions"`
	Selected bool   `json:"selected,omitempty"`
}

func (r ProjectRow) key() string { return r.Cwd }

// CurrentView is the session the window shows.
type CurrentView struct {
	Worktrees   *proto.WorktreeReview `json:"worktrees,omitempty"`
	EngineID    string                `json:"engineId,omitempty"`
	External    string                `json:"external,omitempty"`
	Rewind      *RewindView           `json:"rewind,omitempty"`
	Find        *FindView             `json:"find,omitempty"`
	JumpID      string                `json:"jumpId,omitempty"`
	JumpRequest int                   `json:"jumpRequest,omitempty"`
	ID          string                `json:"id"`
	Title       string                `json:"title"`
	Project     string                `json:"project"`
	Cwd         string                `json:"cwd"`
	// ProjectDir is the folder of its project: not Cwd in a worktree.
	ProjectDir string       `json:"projectDir"`
	State      SessionState `json:"state"`
	// Asking is what it waits for the user to do: "等你允许".
	Asking string    `json:"asking,omitempty"`
	Jobs   []JobView `json:"jobs,omitempty"`
	// Subtitle is the line under the title: "calc、main", or "正在运行".
	Subtitle string `json:"subtitle"`
	Branch   string `json:"branch,omitempty"`
	// Model, Mode and Effort are the session's settings, as the pickers
	// under the composer show them.
	Model  string `json:"model"`
	Mode   string `json:"mode"`
	Effort string `json:"effort,omitempty"`
	// ModelID and EffortName are the picked model's id and the effort's
	// name ("高"); Models and Efforts are the choices.
	ModelID string `json:"modelId"`
	// Provider is whose models these are, of its agent's providers; SignIn
	// says that there are none before a sign-in.
	Provider   string   `json:"provider,omitempty"`
	SignIn     bool     `json:"signIn,omitempty"`
	EffortName string   `json:"effortName,omitempty"`
	Models     []Option `json:"models"`
	Efforts    []Option `json:"efforts"`
	// Start is what a session with nothing in it yet offers.
	Start *StartView `json:"start,omitempty"`
	// Worktree is the folder of a session that has its own.
	Worktree string `json:"worktree,omitempty"`
	// Context is how full the model's context is, 0 to 1.
	Context float64 `json:"context"`
	// Usage breaks down context tokens and account quota for the popover.
	Usage *ContextUsage `json:"usage,omitempty"`
	// Older is there being earlier messages to load.
	Older bool `json:"older,omitempty"`
	// Pinned and Archived are the session's flags, for its menu.
	Pinned   bool `json:"pinned,omitempty"`
	Archived bool `json:"archived,omitempty"`
	// Changes sum up what the session's turns changed.
	Changes *ChangeSummary `json:"changes,omitempty"`
	// Overview is what it works with, for the overview.
	Overview *OverviewView `json:"overview,omitempty"`
	// Since is when the running turn started, in Unix milliseconds, 0
	// when none runs: the toolbar counts up from it.
	Since    int64  `json:"since,omitempty"`
	Activity string `json:"activity,omitempty"` // short, localized name of the current operation
	// TurnStatus is "", "running", "stalled", or "missing_end".
	TurnStatus string `json:"turnStatus,omitempty"`
	// LastActivity is the Unix milliseconds timestamp of the latest turn activity.
	LastActivity int64 `json:"lastActivity,omitempty"`
	// Editor is the menu's "用 VS Code 打开", "" with no editor installed.
	Editor string `json:"editor,omitempty"`
	// Handoff is the menu's move to or from a worktree, "" when it can't.
	Handoff string `json:"handoff,omitempty"`
}

// ContextUsage is what fills the model's context, and what is left of the
// account's quota, shown from the dock's pie.
type ContextUsage struct {
	// Used and Limit are token counts as text ("18.2K"); Limit is "" when
	// the model's is unknown, and Used until it was counted.
	Used  string `json:"used,omitempty"`
	Limit string `json:"limit,omitempty"`
	// Parts add up to Used.
	Parts []ContextPart `json:"parts"`
	// Note says when the conversation is summed up by itself.
	Note string `json:"note,omitempty"`
	// CanCompact is the conversation being such that it can be summed up now.
	CanCompact bool   `json:"canCompact,omitempty"`
	Account    string `json:"account,omitempty"`
	QuotaPct   int    `json:"quotaPct"`
	QuotaReset string `json:"quotaReset,omitempty"`
}

// ContextPart is one kind of what is in the context.
type ContextPart struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Tokens string `json:"tokens"`
	// Share is its part of the limit, 0 to 1.
	Share float64 `json:"share"`
}

// ChangeSummary is what turns changed, for the change line and inspector.
type ChangeSummary struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

// TaskView is the compact dock plan progress card.
type TaskView struct {
	Budget string `json:"budget,omitempty"`
	ID     string `json:"id"`
	Title  string `json:"title"`
	Review bool   `json:"review,omitempty"` // proposed, not approved yet
	// Open is the card being the only place that shows the plan in full.
	Open    bool      `json:"open,omitempty"`
	Check   string    `json:"check,omitempty"`   // how the plan is to be checked
	Summary string    `json:"summary,omitempty"` // pause reason or outstanding results
	Paused  bool      `json:"paused,omitempty"`
	Rows    []TaskRow `json:"rows"`
	Done    int       `json:"done"`           // explicitly reported complete, not independently verified
	Now     int       `json:"now"`            // a reported step only, -1 between steps
	Next    string    `json:"next,omitempty"` // collapsed label while waiting for a step to start
	Action  string    `json:"action,omitempty"`
	Label   string    `json:"label,omitempty"`
	Pending bool      `json:"pending,omitempty"`
}

// TaskRow is one step of a plan. State also distinguishes a paused step
// from one waiting for user input ("asking").
type TaskRow struct {
	Since  int64  `json:"since,omitempty"` // live step clock, including earlier active intervals
	Took   string `json:"took,omitempty"`
	Text   string `json:"text"`
	State  string `json:"state"`
	Status string `json:"status"` // State in words
	Note   string `json:"note,omitempty"`
	Detail string `json:"detail,omitempty"` // observed tool calls and changes, without raw output
}

// SendResolutionView reports the reconnect receipt outcome of an interrupted
// send mutation so the composer can reconcile its local draft and banner.
type SendResolutionView struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId,omitempty"`
	Method    string `json:"method"`
	Status    string `json:"status"` // "completed", "failed", "unknown", "accepted"
	Text      string `json:"text,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ComposerView is the state of the composer: what it holds and offers.
type ComposerView struct {
	ResumeQueue bool      `json:"resumeQueue,omitempty"`
	Task        *TaskView `json:"task,omitempty"`
	// Draft is what was being written to the current session when it was
	// last left.
	Draft string `json:"draft"`
	// DraftFor is the session Draft belongs to: the page takes it when it
	// opens that session.
	DraftFor  string `json:"draftFor,omitempty"`
	DraftBase string `json:"draftBase,omitempty"`
	// ResolvedSend reports the latest reconnect receipt outcome for this session.
	ResolvedSend *SendResolutionView `json:"resolvedSend,omitempty"`
	// Placeholder is the composer's hint, which says what sending does now.
	Placeholder string `json:"placeholder"`
	// CanSend is sending being possible now.
	CanSend bool `json:"canSend"`
	// CanEdit is typing in the composer being allowed now (including offline).
	CanEdit bool `json:"canEdit"`
	// Continues is Return in an empty composer going on with the last turn,
	// which stopped before it was done.
	Continues bool `json:"continues,omitempty"`
	// ContinueItem is the notice that offers it.
	ContinueItem string `json:"continueItem,omitempty"`
	// Rest is how the last turn came to rest without an end of its own,
	// until it goes on or the user puts it away.
	Rest *RestView `json:"rest,omitempty"`
	// Resume offers to go on when the quota that ended the last turn is back.
	Resume *ResumeView `json:"resume,omitempty"`
	// Busy makes the send button stop the turn.
	Busy bool `json:"busy"`
	// Queued are prompts waiting for the turn to end.
	Queued []QueuedPrompt `json:"queued"`
	// DraftRev changes when Draft was replaced for the user, as by going
	// back to a prompt: the page then takes it though the session is open.
	DraftRev int `json:"draftRev,omitempty"`
	// Attachments are the images the next prompt takes along.
	Attachments []Attachment `json:"attachments,omitempty"`
	// ImageWarning warns when images are attached but the active model does not support images.
	ImageWarning string `json:"imageWarning,omitempty"`
	// Plan is the session reading and planning only.
	Plan bool `json:"plan,omitempty"`
	// Goal is the session working in persistent goal mode.
	Goal bool `json:"goal,omitempty"`
	// Side is the question asked aside (/btw) and its answer.
	Side *SideView `json:"side,omitempty"`
	// Suggestion is a follow-up the composer offers.
	Suggestion string `json:"suggestion,omitempty"`
	// Commands are the / commands, best first.
	Commands []SlashCommand `json:"commands"`
	// Fresh is the session having nothing in it yet; its footer offers
	// the folder (Project), the branch and a worktree.
	Fresh       bool     `json:"fresh,omitempty"`
	Project     string   `json:"project,omitempty"`
	Branch      string   `json:"branch,omitempty"`
	Branches    []string `json:"branches,omitempty"`
	Worktree    bool     `json:"worktree,omitempty"`
	CanWorktree bool     `json:"canWorktree,omitempty"`
}

// Attachment is an image or file waiting to be sent.
type Attachment struct {
	DownloadKey string `json:"downloadKey,omitempty"`
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind,omitempty"` // "image" or "file"
	Preview     string `json:"preview,omitempty"`
}

// SideView is a question asked aside; Answer and Err are "" until it is
// answered.
type SideView struct {
	Question string `json:"question"`
	Answer   string `json:"answer,omitempty"`
	Err      string `json:"err,omitempty"`
}

// QueuedPrompt is a prompt waiting for the turn to end.
type QueuedPrompt struct {
	Original string `json:"original"`
	Editable bool   `json:"editable"`
	ID       string `json:"id"`
	Text     string `json:"text"`
	// Sendable is whether Send Now can take it now: into an idle session, or
	// into the running turn of an agent that takes prompts mid-turn.
	Sendable bool `json:"sendable"`
}

// SlashCommand is a / command of the composer.
type SlashCommand struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	// Args is a hint for what may follow the name.
	Args string `json:"args,omitempty"`
	// Page is a command the page carries out by opening part of itself.
	Page bool `json:"page,omitempty"`
}

// ItemKind is what an Item is.
type ItemKind string

const (
	ItemUserMessage  ItemKind = "user_message"
	ItemAgentMessage ItemKind = "agent_message"
	ItemAgentThought ItemKind = "agent_thought"
	ItemToolCall     ItemKind = "tool_call"
	ItemNotice       ItemKind = "notice"
	// ItemFold is a line that folds the items whose Parent it is: a
	// finished turn's work ("已工作 18 秒"), or the steps between two things the agent
	// says. Streaming while they run, when Tool is the call it is at.
	ItemFold ItemKind = "fold"
	// ItemTurnSummary closes a finished turn with what it changed.
	ItemTurnSummary ItemKind = "turn_summary"
	// ItemTurnActions is the row under the last reply: copy it, retry
	// the turn, and when it ended.
	ItemTurnActions ItemKind = "turn_actions"
	// ItemPreview is an HTML page the turn wrote: Text is its path in the
	// session's folder, and Detail changes when it is to be read again.
	ItemPreview ItemKind = "preview"
	// ItemOlder loads what came before.
	ItemOlder ItemKind = "older"
)

// Item is an entry of the transcript: a message, a tool call or a notice,
// as ACP v2's session updates, or a line the view adds to them.
type Item struct {
	ID   string   `json:"id"`
	Kind ItemKind `json:"kind"`
	// Text is a message's text, which streams, or a notice's or fold's.
	Text string `json:"text,omitempty"`
	// Parent is the fold the item is shown in, when it is open.
	Parent string `json:"parent,omitempty"`
	// Streaming is a message still arriving.
	Streaming bool `json:"streaming,omitempty"`
	// PanelKey identifies a saved interactive reply across history loads.
	PanelKey string `json:"panelKey,omitempty"`
	// Images counts the images of a user message.
	Images    int          `json:"images,omitempty"`
	SentFiles []Attachment `json:"sentFiles,omitempty"`
	// SentImages holds thumbnails for sent images in a user message.
	SentImages []Attachment `json:"sentImages,omitempty"`
	// Files names the non-image file attachments of a user message.
	Files []string `json:"files,omitempty"`
	// Detail is a fold's or thought's second part: "读取 2 个文件", "3 秒".
	Detail string `json:"detail,omitempty"`
	// Tone colors a notice.
	Tone Tone `json:"tone,omitempty"`
	// TurnSeq names the turn a user message starts or a summary closes.
	TurnSeq int64 `json:"turnSeq,omitempty"`
	// Tool is a tool call's.
	Tool *ToolCall `json:"tool,omitempty"`
	// Summary is a turn summary's.
	Summary *TurnSummary `json:"summary,omitempty"`
	// Error classifies a failed notice for copyable details and safe recovery actions.
	Error *proto.ErrorInfo `json:"error,omitempty"`
}

// RestView is the bar over the composer for a turn that did not simply finish.
type RestView struct {
	// Item is the notice in the transcript that tells the same.
	Item string `json:"item"`
	Text string `json:"text"`
	// Action is what to do about it.
	Action RestAction `json:"action"`
}

// RestAction is what a RestView offers.
type RestAction string

const (
	RestContinue RestAction = "continue"
	RestStop     RestAction = "stop"
)

func (it Item) key() string        { return it.ID }
func (it Item) streamText() string { return it.Text }
func (it Item) withoutText() any   { it.Text = ""; return it }

func itemEqualRest(it, o *Item) bool {
	if it.ID != o.ID || it.Kind != o.Kind || it.Parent != o.Parent ||
		it.Streaming != o.Streaming || it.Images != o.Images ||
		it.Detail != o.Detail || it.Tone != o.Tone || it.TurnSeq != o.TurnSeq {
		return false
	}
	if len(it.Files) != len(o.Files) || len(it.SentImages) != len(o.SentImages) {
		return false
	}
	if !slices.Equal(it.SentFiles, o.SentFiles) || !slices.Equal(it.Files, o.Files) || !slices.Equal(it.SentImages, o.SentImages) {
		return false
	}
	if it.Tool == o.Tool && it.Summary == o.Summary && it.Error == o.Error {
		return true
	}
	if (it.Tool == nil) != (o.Tool == nil) || (it.Summary == nil) != (o.Summary == nil) || (it.Error == nil) != (o.Error == nil) {
		return false
	}
	aCopy, bCopy := *it, *o
	aCopy.Text, bCopy.Text = "", ""
	a, _ := json.Marshal(aCopy)
	b, _ := json.Marshal(bCopy)
	return bytes.Equal(a, b)
}

func (it Item) equalRest(other any) bool {
	o, ok := other.(Item)
	if !ok {
		return false
	}
	return itemEqualRest(&it, &o)
}

// Tone is how a line reads: good, bad or a warning.
type Tone string

const (
	ToneNone Tone = ""
	ToneOK   Tone = "ok"
	ToneBad  Tone = "bad"
	ToneWarn Tone = "warn"
)

// ToolKind is the kind of a tool call, as ACP's.
type ToolKind string

const (
	KindRead    ToolKind = "read"
	KindEdit    ToolKind = "edit"
	KindDelete  ToolKind = "delete"
	KindMove    ToolKind = "move"
	KindSearch  ToolKind = "search"
	KindExecute ToolKind = "execute"
	KindThink   ToolKind = "think"
	KindFetch   ToolKind = "fetch"
	KindOther   ToolKind = "other"
)

// ToolStatus is how a tool call stands, as ACP's.
type ToolStatus string

const (
	ToolPending    ToolStatus = "pending"
	ToolInProgress ToolStatus = "in_progress"
	ToolCompleted  ToolStatus = "completed"
	ToolFailed     ToolStatus = "failed"
	ToolCancelled  ToolStatus = "cancelled"
)

// ToolCall is a tool call, as ACP v2's tool_call_update.
type TaskNode struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	// State is "" while it waits, then "run", "done", "fail" or "skip".
	State string `json:"state,omitempty"`
	// Line says what it waits for, why it failed or did not run.
	Line  string   `json:"line,omitempty"`
	Steps []string `json:"steps,omitempty"`
	// Output is what it answered.
	Output string `json:"output,omitempty"`
	// Since is when it started, in Unix ms, while it runs; Took how long it
	// ran, "3:13".
	Since int64  `json:"since,omitempty"`
	Took  string `json:"took,omitempty"`
}

// JobView is a command the agent left running in the background.
type JobView struct {
	ID      string `json:"id"`
	Command string `json:"command"`
	State   string `json:"state"` // "run", "done", "fail" or "skip" when it was stopped
	Note    string `json:"note,omitempty"`
	Since   int64  `json:"since,omitempty"`
	Took    string `json:"took,omitempty"`
}

type ToolCall struct {
	Command    string     `json:"command,omitempty"`
	Path       string     `json:"path,omitempty"`
	OutputKey  *int       `json:"outputKey,omitempty"`
	ToolCallID string     `json:"toolCallId"`
	Name       string     `json:"name"`
	Kind       ToolKind   `json:"kind"`
	Status     ToolStatus `json:"status"`
	// Title is the verb of the row, "读取"; Target what it acts on, in
	// monospace, "add.go".
	Title  string `json:"title"`
	Target string `json:"target,omitempty"`
	// Result sums up what came of it on the row's right: "+1 −1",
	// "1 个失败".
	Result     string `json:"result,omitempty"`
	ResultTone Tone   `json:"resultTone,omitempty"`
	// Content is what it produced, shown when the row opens.
	Content   []ToolContent `json:"content"`
	Locations []Location    `json:"locations,omitempty"`
	Tasks     []TaskNode    `json:"tasks,omitempty"`
	// Tail is the last lines a running command said.
	Tail string `json:"tail,omitempty"`
	// Since is when a running call started, in Unix ms, for its seconds.
	Since int64 `json:"since,omitempty"`
}

// ToolContent is a part of a tool call's content, as ACP's.
type ToolContent struct {
	// Type is "content" (Text), "diff" (Diff) or "terminal" (Text, a
	// command's output).
	Type string    `json:"type"`
	Text string    `json:"text,omitempty"`
	Diff *FileDiff `json:"diff,omitempty"`
}

// Location is a file a tool call touches.
type Location struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

// FileDiff is the change of one file, cut into hunks by Go.
type FileDiff struct {
	OldHTML  *string `json:"oldHtml,omitempty"`
	NewHTML  *string `json:"newHtml,omitempty"`
	OldImage string  `json:"oldImage,omitempty"`
	NewImage string  `json:"newImage,omitempty"`
	Path     string  `json:"path"`
	// Operation is "add", "delete" or "modify", as ACP v2's DiffChange.
	Operation string `json:"operation"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Hunks     []Hunk `json:"hunks"`
	// Note says more: "替换了 3 处".
	Note string `json:"note,omitempty"`
	// Truncated is more lines than are shown.
	Truncated int `json:"truncated,omitempty"`
}

// Hunk is a run of changed lines with context.
type Hunk struct {
	Header string     `json:"header"`
	Lines  []DiffLine `json:"lines"`
}

// DiffLine is a line of a hunk.
type DiffLine struct {
	// Kind is "add", "del" or "ctx".
	Kind string `json:"kind"`
	// Old and New are its line numbers, 0 where it has none.
	Old  int    `json:"old,omitempty"`
	New  int    `json:"new,omitempty"`
	Text string `json:"text"`
	// Toks color Text by its syntax; none when it is plain.
	Toks []Tok `json:"toks,omitempty"`
}

// TurnSummary is what a finished turn changed.
type TurnSummary struct {
	Files    int    `json:"files"`
	Added    int    `json:"added"`
	Removed  int    `json:"removed"`
	Reverted bool   `json:"reverted,omitempty"`
	Text     string `json:"text"`
	// Paths are the changed files' names, the first few: "calc.go, calc_test.go".
	Paths string `json:"paths,omitempty"`
	// Took and Cost are how long it ran and what it cost, "" when unknown.
	Took string `json:"took,omitempty"`
	Cost string `json:"cost,omitempty"`
}

// PermissionKind is the kind of a permission option, as ACP's.
type PermissionKind string

const (
	AllowOnce    PermissionKind = "allow_once"
	AllowAlways  PermissionKind = "allow_always"
	RejectOnce   PermissionKind = "reject_once"
	RejectAlways PermissionKind = "reject_always"
)

// PermissionOption is an answer to a permission request.
type PermissionOption struct {
	OptionID string         `json:"optionId"`
	Name     string         `json:"name"`
	Kind     PermissionKind `json:"kind"`
	// Description says what it lets run: "放行：以 go test 开头的命令".
	Description string `json:"description,omitempty"`
}

// Subject is what a permission request is about, as ACP v2's: a tool call,
// or a command to run in a folder.
type Subject struct {
	// Type is "tool_call" or "command".
	Type       string `json:"type"`
	ToolCallID string `json:"toolCallId,omitempty"`
	Command    string `json:"command,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	// Text shows a subject that is neither: the paths or arguments.
	Text string `json:"text,omitempty"`
}

// PermissionRequest asks the user to allow something, as ACP v2's
// session/request_permission, or to answer a question.
type PermissionRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	// Title is what it asks to do, "修改 refund.ts", or "需要你回答"; Where
	// is the folder of the file it names.
	Title       string `json:"title"`
	Where       string `json:"where,omitempty"`
	Description string `json:"description,omitempty"`
	// Task is what the sub-agent that asks is doing.
	Task    string  `json:"task,omitempty"`
	Subject Subject `json:"subject"`
	// Diff is what a file change would change.
	Diff    *FileDiff          `json:"diff,omitempty"`
	Options []PermissionOption `json:"options"`
	// Question is what a question asks; Options are then its choices,
	// answered with AnswerQuestion.
	Question string `json:"question,omitempty"`
	// Editable lets the user change the command before it runs.
	Editable bool `json:"editable,omitempty"`
	// Answering is the answer being on its way.
	Answering bool `json:"answering,omitempty"`
}

func (p PermissionRequest) key() string { return p.ID }
