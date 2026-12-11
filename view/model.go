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

// View is everything the page shows.
type View struct {
	Rev         int64               `json:"rev"`
	App         AppView             `json:"app"`
	Current     *CurrentView        `json:"current"`
	Sessions    []SessionRow        `json:"sessions"`
	Items       []Item              `json:"items"`
	Permissions []PermissionRequest `json:"permissions"`
}

// Connection is where the link to the kernel stands.
type Connection string

const (
	ConnStarting     Connection = "starting"
	ConnSyncing      Connection = "syncing"
	ConnReady        Connection = "ready"
	ConnDisconnected Connection = "disconnected"
)

// AppView is the state of the app as a whole.
type AppView struct {
	Connection Connection `json:"connection"`
	// Cwd is the folder new sessions start in.
	Cwd string `json:"cwd"`
	// Project is the name of Cwd.
	Project string `json:"project"`
	// Error is what went wrong with the user's last action, or the link.
	Error string `json:"error,omitempty"`
}

// SessionState is how a session's turn stands, as ACP v2's state_update.
type SessionState string

const (
	StateIdle           SessionState = "idle"
	StateRunning        SessionState = "running"
	StateRequiresAction SessionState = "requires_action"
)

// SessionRow is a session in the sidebar.
type SessionRow struct {
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Project string       `json:"project"`
	Cwd     string       `json:"cwd"`
	State   SessionState `json:"state"`
	// Group is the sidebar section it is listed in.
	Group SessionGroup `json:"group"`
	// Waiting says what the session waits for, in its group "waiting".
	Waiting  string `json:"waiting,omitempty"`
	Unread   bool   `json:"unread,omitempty"`
	Failed   bool   `json:"failed,omitempty"`
	Pinned   bool   `json:"pinned,omitempty"`
	Archived bool   `json:"archived,omitempty"`
	Selected bool   `json:"selected,omitempty"`
	// Ago is how long ago it last changed, for the row: "3 分钟".
	Ago string `json:"ago"`
}

func (r SessionRow) key() string { return r.ID }

// SessionGroup is a section of the sidebar.
type SessionGroup string

const (
	GroupWaiting SessionGroup = "waiting" // 等你处理
	GroupRunning SessionGroup = "running" // 运行中
	GroupRecent  SessionGroup = "recent"  // 最近
)

// CurrentView is the session the window shows.
type CurrentView struct {
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Project string       `json:"project"`
	Cwd     string       `json:"cwd"`
	State   SessionState `json:"state"`
}

// Item is an entry of the transcript: a message, a tool call or a notice,
// as ACP v2's session updates.
type Item struct {
	ID   string   `json:"id"`
	Kind ItemKind `json:"kind"`
	Text string   `json:"text,omitempty"`
}

func (it Item) key() string        { return it.ID }
func (it Item) streamText() string { return it.Text }
func (it Item) withoutText() any   { it.Text = ""; return it }

// ItemKind is what an Item is.
type ItemKind string

const (
	ItemUserMessage  ItemKind = "user_message"
	ItemAgentMessage ItemKind = "agent_message"
	ItemAgentThought ItemKind = "agent_thought"
	ItemToolCall     ItemKind = "tool_call"
	ItemNotice       ItemKind = "notice"
)

// PermissionRequest asks the user to allow something, as ACP v2's
// session/request_permission.
type PermissionRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Title     string `json:"title"`
}

func (p PermissionRequest) key() string { return p.ID }
