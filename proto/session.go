package proto

import (
	"crypto/sha256"
	"fmt"
	"time"
)

// 会话：列表、快照、草稿、回退、工作树和备份。

// Session is a conversation in a workspace.
type Session struct {
	Empty   bool   `json:"empty,omitempty"`
	Engine  string `json:"engine,omitempty"`
	ID      string `json:"id"`
	Title   string `json:"title"`
	Cwd     string `json:"cwd"`
	Account string `json:"account"`
	Model   string `json:"model"`
	Effort  string `json:"effort,omitempty"`
	Mode    string `json:"mode"` // ask, auto, full
	// Agent is the primary agent that leads the turns: build when empty,
	// plan, or one of the folder's or the user's own.
	Agent    string    `json:"agent,omitempty"`
	ParentID string    `json:"parentId,omitempty"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
	// State is set only in the list: "run" while a turn runs, "wait"
	// while it waits for an approval.
	State string `json:"state,omitempty"`
	// Jobs, only in the list too, are its background commands.
	Jobs []Job `json:"jobs,omitempty"`
	// Pinned and Archived place it in the sidebar; Mark is "unread" or
	// "fail" for a turn that ended unseen.
	Pinned   bool   `json:"pinned,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	Mark     string `json:"mark,omitempty"`
	// SnoozedUntil keeps it out of the sidebar until then; ResumeAt is when
	// it goes on by itself, as the user asked for after its quota ran out.
	// A turn that starts takes both back.
	SnoozedUntil time.Time `json:"snoozedUntil,omitzero"`
	ResumeAt     time.Time `json:"resumeAt,omitzero"`
	Worktree     bool      `json:"worktree,omitempty"`
	Repo         string    `json:"repo,omitempty"`
	// WorktreeBase is the branch its worktree was made from.
	WorktreeBase string `json:"worktreeBase,omitempty"`
}

// SessionFlag changes how the sidebar shows a session; nil leaves a
// field as it is.
type SessionFlag struct {
	SessionID string  `json:"sessionId"`
	Pinned    *bool   `json:"pinned,omitempty"`
	Archived  *bool   `json:"archived,omitempty"`
	Mark      *string `json:"mark,omitempty"`
	// Snooze and Resume set SnoozedUntil and ResumeAt, the zero time none.
	Snooze *time.Time `json:"snooze,omitempty"`
	Resume *time.Time `json:"resume,omitempty"`
}

// SessionCreate makes a session. Empty fields take defaults.
type SessionCreate struct {
	Engine   string `json:"engine,omitempty"`
	Cwd      string `json:"cwd"`
	Title    string `json:"title,omitempty"`
	Account  string `json:"account,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Worktree bool   `json:"worktree,omitempty"`
}

// SessionRef names a session.
type SessionRef struct {
	SessionID string `json:"sessionId"`
}

// AgentPlan is the Agent of a session in plan mode: it reads and proposes a
// plan, and changes nothing.
const AgentPlan = "plan"

// AgentGoal is the Agent of a session in goal mode: it keeps working toward
// the stated objective until acceptance criteria are verified.
const AgentGoal = "goal"

// SessionUpdate changes the given fields of a session.
type SessionUpdate struct {
	SessionID string  `json:"sessionId"`
	Title     *string `json:"title,omitempty"`
	Account   *string `json:"account,omitempty"`
	Model     *string `json:"model,omitempty"`
	Effort    *string `json:"effort,omitempty"`
	Mode      *string `json:"mode,omitempty"`
	Agent     *string `json:"agent,omitempty"`
	Worktree  *bool   `json:"worktree,omitempty"`
	// WorktreeBase has the worktree of a new session start from a branch.
	WorktreeBase *string `json:"worktreeBase,omitempty"`
}

// Snapshot is a session's state at a revision.
type Snapshot struct {
	DraftBase      string     `json:"draftBase,omitempty"`
	DraftImages    []Image    `json:"draftImages,omitempty"`
	Session        Session    `json:"session"`
	Revision       int64      `json:"revision"`
	Running        bool       `json:"running"`
	LastActivityAt time.Time  `json:"lastActivityAt,omitempty"`
	Queued         []Queued   `json:"queued,omitempty"`    // prompts waiting for the turn to take them
	Approvals      []Approval `json:"approvals,omitempty"` // waiting for the user
	Draft          string     `json:"draft,omitempty"`     // what the user was writing to it
}

// MethodFilesFind finds the files of a workspace a query names, for the
// composer's @: FilesQuery → []string, paths relative to Cwd, best first.
const MethodFilesFind = "files.find"

type FilesQuery struct {
	Cwd   string `json:"cwd"`
	Query string `json:"query"`
	Limit int    `json:"limit,omitempty"` // 20 when zero
}

// MethodDraftSet keeps what the user is writing to a session, so that it
// is there when they come back to it, after a crash too: DraftSet → {}.
const MethodDraftSet = "draft.set"

// MethodRewind returns a session to a prompt the user sent.
// Rewind → RewindResult. Action "both" restores files and drops the
// conversation from that prompt on, "conversation" drops only the
// conversation, "code" restores only files, "summarize" summarizes
// the conversation from that prompt on while keeping earlier turns,
// and "summarize_before" summarizes earlier turns up to that prompt. A
// shell command's effects are not files, so they stay.
const MethodRewind = "session.rewind"

// Rewind names the turn.start of the prompt to return to.
type Rewind struct {
	SessionID string `json:"sessionId"`
	TurnSeq   int64  `json:"turnSeq"`
	Action    string `json:"action"` // both, conversation, code, summarize, summarize_before
}

// RewindResult is what a rewind did. Prompt is set when the conversation
// was dropped, for the composer to offer again. Conflicts are files that
// no longer match the record; the conversation is then left in place.
type RewindResult struct {
	TurnSeq   int64    `json:"turnSeq"`
	Action    string   `json:"action"`
	Prompt    string   `json:"prompt,omitempty"`
	Paths     []string `json:"paths,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
}

func DraftBase(data []byte, token string) string {
	if token == "" {
		return DraftRevision(data)
	}
	return DraftRevision(data) + ":" + token
}
func DraftRevision(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

// DraftSet is a session's draft; empty forgets it.
type DraftSet struct {
	WriteID string `json:"writeId,omitempty"`
	// Expected is the content revision of the text or attachments being edited.
	Expected string `json:"expected,omitempty"`
	// A non-nil Images replaces only attachments, leaving the text alone.
	Images    *[]Image `json:"images,omitempty"`
	SessionID string   `json:"sessionId"`
	Text      string   `json:"text"`
}

// ContextUsage is how full the model's context would be with the session's
// next request, in tokens, and with what. Window is 0 when unknown.
type ContextUsage struct {
	Window   int `json:"window"`
	Used     int `json:"used"`
	System   int `json:"system"`
	Tools    int `json:"tools"`
	Messages int `json:"messages"`
	Images   int `json:"images"`
	// CompactAt is the size from which earlier messages are summed up.
	CompactAt int `json:"compactAt"`
}

const MethodSearch = "search"

type SearchQuery struct {
	Query     string `json:"query,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Offset    int    `json:"offset,omitempty"`
}

type SearchHit struct {
	SessionID string    `json:"sessionId,omitempty"`
	Seq       int64     `json:"seq,omitempty"`
	Role      string    `json:"role,omitempty"`
	Snippet   string    `json:"snippet,omitempty"`
	At        time.Time `json:"at,omitempty"`
}

// EventFallback records a turn moving to a backup account.
const EventFallback = "fallback"

type Fallback struct {
	From  string `json:"from"` // account/model
	To    string `json:"to"`
	Error string `json:"error"`
}

// EventCompaction replaces the conversation before it with a summary in
// what the model is sent; durable; Compaction.
const EventCompaction = "compaction"

type Compaction struct {
	Summary string `json:"summary"`
	Asked   bool   `json:"asked,omitempty"`   // the user asked for it, the context was not full
	Partial bool   `json:"partial,omitempty"` // summarizes only from a rewind point on; earlier turns stay
	UpToSeq int64  `json:"upToSeq,omitempty"` // summarizes messages with seq < UpToSeq; later turns stay
}

// EventAgentCompacted tells that an external agent summed up the earlier
// messages of its own context. The conversation Versta keeps stays whole.
const EventAgentCompacted = "agent.compacted" // durable

// EventOutcome is a notice about a command whose result was checked after
// a restart. Durable; OutcomeNote. It does not ask the agent to do the
// command again.
const EventOutcome = "outcome"

// OutcomeNote is what to write into a session about one command. Text is
// already phrased for the user. ID is the command id, not a message body.
type OutcomeNote struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId,omitempty"`
	Status    string `json:"status"`
	Text      string `json:"text"`
}

const MethodBackup = "session.backup"

const MethodRestore = "session.restore"

type BackupFile struct {
	Path      string `json:"path"`
	SessionID string `json:"sessionId,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
}

const MethodWorktrees = "session.worktrees"

type WorktreeAction struct {
	SessionID string `json:"sessionId"`
	Action    string `json:"action"`
	Target    string `json:"target,omitempty"`
}

type WorktreeReview struct {
	SessionID string     `json:"sessionId"`
	Branch    string     `json:"branch,omitempty"`
	Local     string     `json:"local,omitempty"`
	Diff      string     `json:"diff,omitempty"`
	Diverged  bool       `json:"diverged,omitempty"`
	Merging   bool       `json:"merging,omitempty"`
	Conflicts []string   `json:"conflicts,omitempty"`
	Leftovers []Leftover `json:"leftovers,omitempty"`
}

type Leftover struct {
	Branch string `json:"branch"`
	Path   string `json:"path,omitempty"`
	Safe   bool   `json:"safe,omitempty"`
}

// PanelState is a local checkpoint, separate from model history, drafts and receipts.
// A nil State reads, an empty string forgets, otherwise State contains JSON.
const MethodPanelState = "panel.state"

type PanelState struct {
	SessionID string  `json:"sessionId"`
	Seq       int64   `json:"seq"`
	Key       string  `json:"key"`
	State     *string `json:"state,omitempty"`
}
