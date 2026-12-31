package proto

// 设置。

const (
	MethodSettings    = "settings.get" // → Settings
	MethodSetSettings = "settings.set" // Settings → Settings
	MethodLogout      = "auth.logout"  // AccountRef → {}
)

type TerminalStyle struct {
	Theme  string `json:"theme"`
	Cursor string `json:"cursor"`
	Blink  bool   `json:"blink"`
	Font   string `json:"font"`
	Size   int    `json:"size"`
	// LineHeight is in hundredths of the font's, Scrollback in lines.
	LineHeight int `json:"lineHeight"`
	Scrollback int `json:"scrollback"`
	// CopyOnSelect puts what is selected on the clipboard; OptionMeta has
	// the Option key be Meta, as readline and Emacs want, not type symbols.
	CopyOnSelect bool `json:"copyOnSelect"`
	OptionMeta   bool `json:"optionMeta"`
}

// Settings are what a new session starts with; empty fields take the
// kernel's defaults.
type Settings struct {
	MaxConcurrent     int             `json:"maxConcurrent,omitempty"`     // zero means unlimited
	BackgroundDaemon  bool            `json:"backgroundDaemon,omitempty"`  // default false (in-process)
	DaemonIdleMinutes int             `json:"daemonIdleMinutes,omitempty"` // 0=default(5m), -1=immediate, 1..1440=custom
	DefaultEngine     string          `json:"defaultEngine,omitempty"`
	EngineModel       string          `json:"engineModel,omitempty"` // of DefaultEngine, "" for its own default
	External          []ExternalAgent `json:"external,omitempty"`
	Terminal          TerminalStyle   `json:"terminal,omitzero"`
	Account           string          `json:"account,omitempty"`
	Model             string          `json:"model,omitempty"`
	Effort            string          `json:"effort,omitempty"`
	Mode              string          `json:"mode,omitempty"`
	// Sub runs sub-agents, Light writes titles and summaries; nil means
	// the session's own model (and, for titles, its first words).
	Sub   *ModelRef `json:"sub,omitempty"`
	Light *ModelRef `json:"light,omitempty"`
	// Fallback moves a turn to the next account, at its default model,
	// when the one in use hits a rate limit or runs out of quota.
	Fallback bool `json:"fallback,omitempty"`
	// Theme is "light" or "dark", or "" to follow the system.
	Theme string `json:"theme,omitempty"`
	// SeedColor is the hex seed color (e.g. "#3B6698") for HCT theme generation.
	SeedColor string `json:"seedColor,omitempty"`
	// ColorStyle selects the HCT derivation strategy: "soft" (default),
	// "vivid", "tinted", or "monochrome".
	ColorStyle string `json:"colorStyle,omitempty"`
	// PureBlack uses true #000000 surface in dark mode when enabled.
	PureBlack bool `json:"pureBlack,omitempty"`
	// Quiet lists what the app does not tell the user about while in the
	// background: "wait", "done", "fail" notifications, or the "badge".
	Quiet []string `json:"quiet,omitempty"`
	// Detail is how much of a finished turn the transcript shows: "" its
	// steps folded into a line, "thinking" its steps and reasoning, "all"
	// every step on its own row.
	Detail string `json:"detail,omitempty"`
	// EnterSteers makes Return, while a turn runs, send into the turn
	// right away, and ⌘Return queue; by default it is the other way.
	EnterSteers bool `json:"enterSteers,omitempty"`
	// PreventSleep keeps the machine awake while a session is actively
	// running (not while waiting for approval), as in Codex and Zed.
	PreventSleep bool `json:"preventSleep,omitempty"`
	// ProtocolLog keeps what external agents report about usage, limits
	// and state in local files, never what was said or done.
	ProtocolLog bool `json:"protocolLog,omitempty"`
	// NoSuggestions disables post-reply ghost prompt suggestions.
	NoSuggestions bool `json:"noSuggestions,omitempty"`
	// ComputerUse offers the agent the computer tool: the screen, the
	// mouse and the keyboard, each call asked for but in full access.
	ComputerUse bool `json:"computerUse,omitempty"`
	// NotifyWhen is when notifications show: "" while the app is in the
	// background, "always", or "never".
	NotifyWhen string `json:"notifyWhen,omitempty"`
	// TextSize zooms the window: "" for its size, "small" or "large".
	TextSize string `json:"textSize,omitempty"`
	// ReduceMotion turns off animations for accessibility.
	ReduceMotion bool `json:"reduceMotion,omitempty"`
	// ReturnKey is what Return does in the composer: "" sends (⇧↩ breaks
	// the line), "newline" breaks the line (⌘↩ sends).
	ReturnKey string `json:"returnKey,omitempty"`
	// CodeTheme colors code in diffs and files: "" the app's colors, which
	// follow the appearance, "github", or "none" for plain text.
	CodeTheme string `json:"codeTheme,omitempty"`
	// Language overrides the UI language: "" follows the system, "zh-Hans", or "en".
	Language string `json:"language,omitempty"`
	// Accent is the tint's color: "" for blue, or "violet", "rose",
	// "amber", "green", "graphite".
	Accent         string   `json:"accent,omitempty"`
	OmittedFolders []string `json:"omittedFolders,omitempty"`
	HiddenProjects []string `json:"hiddenProjects,omitempty"`
	// CollapsedProjects lists workspace cwds collapsed in the sidebar.
	CollapsedProjects []string `json:"collapsedProjects,omitempty"`
	// SidebarWidth and InspectorWidth are the widths, in points, the user
	// dragged the sidebar and the review panel to; 0 is the default.
	SidebarWidth   float32 `json:"sidebarWidth,omitempty"`
	InspectorWidth float32 `json:"inspectorWidth,omitempty"`
	// Overview is the summary showing beside the session.
	Overview bool `json:"overview,omitempty"`
	// BrowserTabs are the pages the panel's browser showed in its tabs,
	// and BrowserTab the one in front, which it opens again, as Safari
	// reopens its windows.
	BrowserTabs []string `json:"browserTabs,omitempty"`
	BrowserTab  int      `json:"browserTab,omitempty"`
	// BrowserDirs are the folders those tabs were opened in, by index: a tab
	// shows in the sessions of its folder. "" is one kept from before.
	BrowserDirs []string `json:"browserDirs,omitempty"`
	// BrowserRecent are the pages seen last, the newest first.
	BrowserRecent []RecentPage `json:"browserRecent,omitempty"`
	// BrowserDownloads is the folder the browser saves downloads to, or
	// "" for Downloads; BrowserAskDownload asks where to save each one, as
	// Safari's "Ask for each download" does.
	BrowserDownloads   string `json:"browserDownloads,omitempty"`
	BrowserAskDownload bool   `json:"browserAskDownload,omitempty"`
	// Rules are exact calls the user allowed in a particular project.
	Rules []Rule `json:"rules,omitempty"`
	// FavoriteModels and RecentModels keep model keys ("account/id") for
	// pinning and quick selection in the model picker.
	FavoriteModels []string `json:"favoriteModels,omitempty"`
	RecentModels   []string `json:"recentModels,omitempty"`
}

type ModelRef struct {
	Account string `json:"account"`
	Model   string `json:"model"`
	Effort  string `json:"effort,omitempty"`
}

// RecentPage is a page the panel's browser showed.
type RecentPage struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// BrowserTab is one tab of the panel's browser.
type BrowserTab struct {
	ID     int    `json:"id"`
	URL    string `json:"url"`
	Title  string `json:"title,omitempty"`
	Active bool   `json:"active,omitempty"`
}

// ExternalAgent is a coding agent CLI Versta runs with its own account: a
// built-in one (codex, claude, agy …) or a custom ACP agent ("acp:…").
// Path, when set, is used alone: there is no fallback to PATH. Args and Env
// are given to the process as they are (Env as KEY=VALUE, stored in plain
// text); built-in agents without Args use their default arguments.
type ExternalAgent struct {
	ID      string   `json:"id"`
	Name    string   `json:"name,omitempty"`
	Path    string   `json:"path,omitempty"`
	Args    []string `json:"args,omitempty"`
	Env     []string `json:"env,omitempty"`
	Enabled bool     `json:"enabled"`
	// Registry is the ACP registry id this agent was added from.
	Registry string `json:"registry,omitempty"`
}
