package view

import (
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// SettingsView is the settings window's content, nil while it is shut or
// the settings are being read.
type SettingsView struct {
	MaxConcurrent     int  `json:"maxConcurrent"`
	BackgroundDaemon  bool `json:"backgroundDaemon,omitempty"`
	DaemonIdleMinutes int  `json:"daemonIdleMinutes,omitempty"` // 0=default(5m), -1=immediate, 1..1440=custom
	CurrentDaemonMode bool `json:"currentDaemonMode,omitempty"`
	// AutoCheckUpdates and AutoDownloadUpdates reflect the desktop updater's
	// preferences; nil when this host does not manage updates.
	AutoCheckUpdates    *bool         `json:"autoCheckUpdates,omitempty"`
	AutoDownloadUpdates *bool         `json:"autoDownloadUpdates,omitempty"`
	Detail              string        `json:"detail"`
	Engines         []EngineRow   `json:"engines,omitempty"`
	DefaultEngine   string        `json:"defaultEngine"`
	EngineOptions   []AgentOption `json:"engineOptions"`
	// EngineModel is the model new sessions start with when DefaultEngine is
	// an external agent, of EngineProvider; EngineModels are the choices.
	EngineModel    string              `json:"engineModel,omitempty"`
	EngineProvider string              `json:"engineProvider,omitempty"`
	EngineModels   []Option            `json:"engineModels,omitempty"`
	Terminal       proto.TerminalStyle `json:"terminal"`
	TerminalThemes []GroupedOption     `json:"terminalThemes"`
	Pane           string              `json:"pane,omitempty"`
	Navigation     int                 `json:"navigation,omitempty"`
	Version        string              `json:"version,omitempty"`
	UpdateNote     string              `json:"updateNote,omitempty"`
	Accounts       []AccountRow        `json:"accounts"`
	// AccountsNote stands in for no accounts: that there are none, or why
	// they could not be read; "" while they are on their way. ModelsLoading
	// is the same of Models.
	AccountsNote  string `json:"accountsNote,omitempty"`
	ModelsLoading bool   `json:"modelsLoading,omitempty"`
	// Providers are what an account can be added from; SignIn is the
	// sign-in under way.
	Providers []ProviderRow `json:"providers"`
	SignIn    *SignInView   `json:"signIn,omitempty"`

	// Model is the default model of new sessions, of Account; Models are
	// that account's.
	Account string   `json:"account"`
	Model   string   `json:"model"`
	Models  []Option `json:"models"`
	Effort  string   `json:"effort"`
	Efforts []Option `json:"efforts"`
	// Sub and Light are the models of sub-agents and of titles and
	// summaries, "account/model", "" for the default one; Roles are the
	// choices for them.
	Sub   string   `json:"sub"`
	Light string   `json:"light"`
	Roles []Option `json:"roles"`
	// Fallback moves a turn to another account when this one runs out;
	// FallbackNote says to which, or why it cannot.
	Fallback     bool   `json:"fallback"`
	CanFallback  bool   `json:"canFallback"`
	FallbackNote string `json:"fallbackNote"`

	EnterSteers bool `json:"enterSteers"`
	ProtocolLog bool `json:"protocolLog"`
	Suggestions bool `json:"suggestions"`
	// NotifyWhen is "", "always" or "never"; Notify* and Badge are the
	// signals that are on.
	NotifyWhen   string `json:"notifyWhen"`
	NotifyWait   bool   `json:"notifyWait"`
	NotifyDone   bool   `json:"notifyDone"`
	NotifyFail   bool   `json:"notifyFail"`
	Badge        bool   `json:"badge"`
	PreventSleep bool   `json:"preventSleep"`

	Theme        string `json:"theme"`
	TextSize     string `json:"textSize"`
	ReduceMotion bool   `json:"reduceMotion"`
	// ReturnKey is "" (Return sends) or "newline"; ReturnKeys the choices.
	ReturnKey  string   `json:"returnKey"`
	ReturnKeys []Option `json:"returnKeys"`
	// CodeTheme colors code: "" follows the appearance; CodeThemes the choices.
	CodeTheme  string   `json:"codeTheme"`
	CodeThemes []Option `json:"codeThemes"`
	// Language is "" (system), "zh-Hans", or "en"; Languages the choices.
	Language  string   `json:"language"`
	Languages []Option `json:"languages"`
	Accent    string   `json:"accent"`
	// Accents are the accent choices, by id.
	Accents []string `json:"accents"`

	Mode  string    `json:"mode"`
	Rules []RuleRow `json:"rules"`

	// Shortcuts are the keys the app answers.
	Shortcuts []ShortcutGroup `json:"shortcuts"`
	// Downloads is the folder the browser saves files to; Tabs how many
	// browser tabs are open; CanClear the browser's data being clearable.
	Downloads string `json:"downloads"`
	Tabs      int    `json:"tabs"`
	CanClear  bool   `json:"canClear"`

	// Agents, Hooks and Plugins are the Extensions tabs beside MCP and
	// Skills; HookEvents are what a hook can run on.
	Agents       []AgentRow  `json:"agents"`
	Hooks        []HookRow   `json:"hooks"`
	HookEvents   []Option    `json:"hookEvents"`
	HooksError   string      `json:"hooksError,omitempty"`
	Plugins      []PluginRow `json:"plugins"`
	PluginsError string      `json:"pluginsError,omitempty"`

	MCP      []MCPRow   `json:"mcp"`
	MCPError string     `json:"mcpError,omitempty"`
	Skills   []SkillRow `json:"skills"`
}

// Option is a choice of a pop-up button.
type Option struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// GroupedOption is an Option under a heading.
type GroupedOption struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group,omitempty"`
}

// AccountRow is a signed-in account.
type AccountRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
	// Quota is the percent left of a subscription, -1 when unknown.
	Quota  int  `json:"quota"`
	Active bool `json:"active,omitempty"`
}

// RuleRow is a call allowed unasked in every session.
type RuleRow struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// MCPRow is an MCP server; Tone is "", "warn" or "bad".
type MCPRow struct {
	Idle    bool   `json:"idle,omitempty"`
	Name    string `json:"name"`
	Scope   string `json:"scope"`
	Target  string `json:"target"`
	Status  string `json:"status"`
	Tone    string `json:"tone,omitempty"`
	Project bool   `json:"project,omitempty"`
	// Untrusted is a project's server that runs once the user trusts it.
	Untrusted bool `json:"untrusted,omitempty"`
	// Failed is a server that did not connect, which may be retried.
	Failed bool `json:"failed,omitempty"`
	// Login is a remote server waiting for the user to sign in; LoginURL
	// is the page of a sign-in under way.
	Login    bool   `json:"login,omitempty"`
	LoginURL string `json:"loginUrl,omitempty"`
}

// SkillRow is a skill.
type SkillRow struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Scope       string `json:"scope"`
	Project     bool   `json:"project,omitempty"`
	Enabled     bool   `json:"enabled"`
}

// SettingsPatch changes the settings of new sessions: each field set is
// changed.
type SettingsPatch struct {
	MaxConcurrent       *int                 `json:"maxConcurrent,omitempty"`
	BackgroundDaemon    *bool                `json:"backgroundDaemon,omitempty"`
	DaemonIdleMinutes   *int                 `json:"daemonIdleMinutes,omitempty"`
	AutoCheckUpdates    *bool                `json:"autoCheckUpdates,omitempty"`
	AutoDownloadUpdates *bool                `json:"autoDownloadUpdates,omitempty"`
	Detail            *string              `json:"detail,omitempty"`
	DefaultEngine     *string              `json:"defaultEngine,omitempty"`
	EngineModel       *string              `json:"engineModel,omitempty"`
	Terminal          *proto.TerminalStyle `json:"terminal,omitempty"`
	Account           *string              `json:"account,omitempty"`
	Model             *string              `json:"model,omitempty"`
	Effort            *string              `json:"effort,omitempty"`
	Sub               *string              `json:"sub,omitempty"`
	Light             *string              `json:"light,omitempty"`
	Fallback          *bool                `json:"fallback,omitempty"`
	EnterSteers       *bool                `json:"enterSteers,omitempty"`
	ProtocolLog       *bool                `json:"protocolLog,omitempty"`
	Suggestions       *bool                `json:"suggestions,omitempty"`
	NotifyWhen        *string              `json:"notifyWhen,omitempty"`
	NotifyWait        *bool                `json:"notifyWait,omitempty"`
	NotifyDone        *bool                `json:"notifyDone,omitempty"`
	NotifyFail        *bool                `json:"notifyFail,omitempty"`
	Badge             *bool                `json:"badge,omitempty"`
	PreventSleep      *bool                `json:"preventSleep,omitempty"`
	Theme             *string              `json:"theme,omitempty"`
	TextSize          *string              `json:"textSize,omitempty"`
	ReduceMotion      *bool                `json:"reduceMotion,omitempty"`
	ReturnKey         *string              `json:"returnKey,omitempty"`
	CodeTheme         *string              `json:"codeTheme,omitempty"`
	Language          *string              `json:"language,omitempty"`
	SidebarWidth      *float32             `json:"sidebarWidth,omitempty"`
	InspectorWidth    *float32             `json:"inspectorWidth,omitempty"`
	Overview          *bool                `json:"overview,omitempty"`
	Accent            *string              `json:"accent,omitempty"`
	Mode              *string              `json:"mode,omitempty"`
	// RemoveRule takes the rule of that index away.
	RemoveRule *int `json:"removeRule,omitempty"`
}

// accents are the accent colors offered, "" being the default blue; each
// has the color token accent-<id>.
var accents = []string{"", "violet", "rose", "amber", "green", "graphite"}

var efforts = []struct {
	id   string
	name label
}{
	{"", locales.Messages.EffortDefault}, {"minimal", locales.Messages.EffortMinimal}, {"low", locales.Messages.EffortLow},
	{"medium", locales.Messages.EffortMedium}, {"high", locales.Messages.EffortHigh}, {"xhigh", locales.Messages.EffortXhigh},
}

// prefs is the settings window's state in the store.
type prefs struct {
	pane       string
	navigation int
	open       bool
}

func (s *Store) settingsView() *SettingsView {
	c := s.c
	if !s.prefs.open || c.Settings == nil {
		return nil
	}
	set := *c.Settings
	now := s.now()
	updateNote := ""
	if s.version != "" {
		updateNote = locales.UpToDate()
	}
	v := &SettingsView{Engines: s.engines(), DefaultEngine: set.DefaultEngine, EngineOptions: s.agentOptions(), Terminal: terminalStyle(&set), TerminalThemes: terminalThemes(), Pane: s.prefs.pane, Navigation: s.prefs.navigation,
		Version: s.version, UpdateNote: updateNote, Accounts: []AccountRow{}, Models: []Option{}, Efforts: []Option{}, Roles: []Option{{"", locales.SameAsDefault()}},
		Account: s.account(), Model: set.Model, Effort: set.Effort, Sub: refKey(set.Sub), Light: refKey(set.Light),
		MaxConcurrent: set.MaxConcurrent, BackgroundDaemon: set.BackgroundDaemon, DaemonIdleMinutes: set.DaemonIdleMinutes, CurrentDaemonMode: s.currentDaemonMode, Detail: set.Detail, Fallback: set.Fallback, EnterSteers: set.EnterSteers, ProtocolLog: set.ProtocolLog, Suggestions: !set.NoSuggestions,
		NotifyWhen: set.NotifyWhen, NotifyWait: !slices.Contains(set.Quiet, "wait"), NotifyDone: !slices.Contains(set.Quiet, "done"),
		NotifyFail: !slices.Contains(set.Quiet, "fail"), Badge: !slices.Contains(set.Quiet, "badge"),
		PreventSleep: set.PreventSleep,
		Theme:        set.Theme, TextSize: set.TextSize, ReduceMotion: set.ReduceMotion,
		Accent: set.Accent, Accents: accents,
		ReturnKey: set.ReturnKey, ReturnKeys: []Option{{"", locales.ReturnSends()}, {"newline", locales.ReturnBreaks()}},
		CodeTheme: set.CodeTheme, CodeThemes: []Option{{"", locales.CodeThemeAuto()}, {"github", "GitHub"}, {"none", locales.CodeThemeNone()}},
		Language: set.Language, Languages: []Option{{"", locales.LanguageSystem()}, {"zh-Hans", "简体中文"}, {"en", "English"}},
		Mode: or(set.Mode, "auto"), Rules: []RuleRow{}, MCP: []MCPRow{}, Skills: []SkillRow{},
		Providers: s.providers(), SignIn: s.signInView(),
		Shortcuts: shortcuts(s.c.Can), Downloads: downloadsDir(set.BrowserDownloads), Tabs: len(set.BrowserTabs),
	}
	if h, ok := s.host.(updatePrefs); ok {
		checks := h.AutomaticChecks()
		downloads := h.AutomaticDownloads()
		v.AutoCheckUpdates = &checks
		v.AutoDownloadUpdates = &downloads
	}
	_, hasBrowser := s.host.(Browsing)
	v.CanClear = hasBrowser && (len(set.BrowserTabs) > 0 || len(set.BrowserRecent) > 0 || len(s.web.titles) > 0)
	var others []string
	for _, a := range c.Accounts {
		r := AccountRow{ID: a.ID, Name: a.Name, Quota: -1, Active: a.ID == v.Account}
		kind := "API Key"
		if a.Subscription {
			kind = locales.Subscription()
		}
		if a.Quota != nil && a.Quota.RemainingPct >= 0 {
			r.Quota = a.Quota.RemainingPct
			r.Detail = locales.QuotaRemaining(a.Quota.RemainingPct)
			if reset := quotaReset(now, a.Quota.ResetAt); reset != "" {
				r.Detail += locales.ClauseSeparator() + reset
			}
		}
		r.Detail = joinNonEmpty(" · ", kind, a.Email, r.Detail)
		v.Accounts = append(v.Accounts, r)
	}
	for _, a := range proto.BackupAccounts(v.Account, c.Accounts) {
		others = append(others, a.Name)
	}
	switch {
	case c.AccountsErr != "":
		v.AccountsNote = c.AccountsErr
	case c.Accounts != nil && len(c.Accounts) == 0:
		v.AccountsNote = locales.NoAccounts()
	}
	_, read := s.models[v.Account]
	v.ModelsLoading = v.AccountsNote == "" && !read && (v.Account == "" || c.ModelsFailed != v.Account)
	v.Fallback = false
	v.CanFallback = false
	v.FallbackNote = locales.FallbackNeedsAccount()
	_ = others
	{
		for _, m := range s.models[v.Account] {
			v.Models = append(v.Models, Option{m.ID, or(m.Name, m.ID)})
			v.Roles = append(v.Roles, Option{v.Account + "/" + m.ID, or(m.Name, m.ID)})
		}
	}
	for _, key := range []string{v.Sub, v.Light} {
		if key != "" && !slices.ContainsFunc(v.Roles, func(o Option) bool { return o.ID == key }) {
			name := key
			if r := s.refOf(key); r != nil {
				name = r.Model
			}
			v.Roles = append(v.Roles, Option{key, name})
		}
	}
	if v.Model != "" && !slices.ContainsFunc(v.Models, func(o Option) bool { return o.ID == v.Model }) {
		v.Models = append(v.Models, Option{v.Model, v.Model})
	}
	if set.DefaultEngine == "" {
		m := s.modelForEffort(proto.Session{Account: v.Account, Model: v.Model})
		v.Efforts = effortOptions(m, true)
		if !slices.Contains(m.Efforts, v.Effort) {
			v.Effort = ""
		}
	}
	if set.DefaultEngine != "" && !s.signedOut(set.DefaultEngine) {
		models := s.models["engine:"+set.DefaultEngine]
		v.EngineModel = set.EngineModel
		if s.providersOf(models) != nil {
			v.EngineProvider = startProvider(models, set.EngineModel)
			models = ofProvider(models, set.EngineModel)
		}
		for _, m := range models {
			v.EngineModels = append(v.EngineModels, Option{m.ID, or(m.Name, m.ID)})
			if v.EngineModel == "" && m.Default {
				v.EngineModel = m.ID
			}
		}
	}
	for i, r := range set.Rules {
		v.Rules = append(v.Rules, RuleRow{i, ruleText(r)})
	}
	if c.MCP != nil {
		v.MCP = s.mcpRows()
		for _, k := range c.MCP.Skills {
			v.Skills = append(v.Skills, SkillRow{Name: k.Name, Description: k.Description, Scope: scope(k.Project), Project: k.Project, Enabled: !k.Disabled})
		}
	}
	s.extensions(v)
	return v
}

// mcpRows are the MCP servers of the folder last read.
func (s *Store) mcpRows() []MCPRow {
	rows := []MCPRow{}
	if s.c.MCP == nil {
		return rows
	}
	for _, m := range s.c.MCP.Servers {
		r := MCPRow{Name: m.Name, Scope: scope(m.Project), Target: m.Target, Project: m.Project}
		switch m.State {
		case "idle":
			r.Status, r.Idle = locales.NotConnected(), true
		case "ok":
			r.Status = locales.ToolsCount(len(m.Tools))
		case "untrusted":
			r.Status, r.Tone, r.Untrusted = locales.McpUntrusted(), "warn", true
		case "fail":
			r.Status, r.Tone, r.Failed = locales.McpConnectFailed(firstLine(m.Error)), "bad", true
		case "auth":
			r.Status, r.Tone, r.Login = locales.McpNeedsLogin(), "warn", true
		default:
			r.Status, r.Tone = locales.McpConnecting(), "warn"
			if m.LoginURL != "" {
				r.Status, r.LoginURL = locales.McpSigningIn(), m.LoginURL
			}
		}
		rows = append(rows, r)
	}
	return rows
}

func scope(project bool) string {
	if project {
		return locales.ScopeProject()
	}
	return locales.ScopeGlobal()
}

// account is the account of new sessions: the settings', or the first.
func (s *Store) account() string {
	if s.c.Settings != nil && s.c.Settings.Account != "" {
		return s.c.Settings.Account
	}
	if len(s.c.Accounts) > 0 {
		return s.c.Accounts[0].ID
	}
	return ""
}

func refKey(r *proto.ModelRef) string {
	if r == nil {
		return ""
	}
	return r.Account + "/" + r.Model
}

// refOf reads what refKey wrote. Both an account and a model may have a
// slash in them, so the account is the longest one known that fits.
func (s *Store) refOf(key string) *proto.ModelRef {
	acc, model, ok := strings.Cut(key, "/")
	for _, a := range s.c.Accounts {
		if rest, fits := strings.CutPrefix(key, a.ID+"/"); fits && len(a.ID) > len(acc) {
			acc, model = a.ID, rest
		}
	}
	if !ok || key == "" {
		return nil
	}
	return &proto.ModelRef{Account: acc, Model: model}
}

func quotaReset(now, at time.Time) string {
	if at.IsZero() || !at.After(now) {
		return ""
	}
	var dur string
	switch d := at.Sub(now); {
	case d >= 24*time.Hour:
		dur = at.Local().Format("01-02")
	case d >= time.Hour:
		dur = locales.AgoHours(int(d / time.Hour))
	default:
		dur = locales.AgoMinutes(max(1, int(d/time.Minute)))
	}
	return locales.QuotaResetsIn(dur)
}

// followSettings asks for what the settings window lacks: the models of
// the account of new sessions.
func (s *Store) followSettings() []proto.Command {
	if !s.prefs.open || s.c.Settings == nil {
		return nil
	}
	return s.requestModels(s.account())
}

// showSettings reads what the settings window shows.
func (s *Store) showSettings(open bool) ([]proto.Command, error) {
	s.engineRows = nil
	s.prefs = prefs{open: open}
	if !open {
		return nil, nil
	}
	var out []proto.Command
	for _, read := range []func() ([]proto.Command, error){s.c.ReadSettings, s.c.ReadMCP, s.c.ReadHooks, s.c.ReadPlugins} {
		cmds, err := read()
		if err != nil {
			return out, err
		}
		out = append(out, cmds...)
	}
	return out, nil
}

// updateSettings applies the patch to the settings of new sessions.
func (s *Store) updateSettings(p SettingsPatch) ([]proto.Command, error) {
	if s.c.Settings == nil {
		return nil, errNoRequest
	}
	set := *s.c.Settings
	set.Quiet = slices.Clone(set.Quiet)
	set.Rules = slices.Clone(set.Rules)
	str := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	flag := func(dst *bool, v *bool) {
		if v != nil {
			*dst = *v
		}
	}
	quiet := func(name string, on *bool) {
		if on == nil {
			return
		}
		set.Quiet = slices.DeleteFunc(set.Quiet, func(q string) bool { return q == name })
		if !*on {
			set.Quiet = append(set.Quiet, name)
		}
	}
	if p.Account != nil && *p.Account != set.Account {
		set.Account, set.Model = *p.Account, ""
	}
	if p.Model != nil && *p.Model != "" && set.Account == "" {
		set.Account = s.account()
	}
	str(&set.Model, p.Model)
	str(&set.Effort, p.Effort)
	if p.Sub != nil {
		set.Sub = s.refOf(*p.Sub)
	}
	if p.Light != nil {
		set.Light = s.refOf(*p.Light)
	}
	// Automatic account/provider fallback is permanently disabled for account safety.
	set.Fallback = false
	flag(&set.EnterSteers, p.EnterSteers)
	flag(&set.ProtocolLog, p.ProtocolLog)
	if p.MaxConcurrent != nil {
		set.MaxConcurrent = *p.MaxConcurrent
	}
	flag(&set.BackgroundDaemon, p.BackgroundDaemon)
	if p.DaemonIdleMinutes != nil {
		m := *p.DaemonIdleMinutes
		if m < -1 {
			m = -1
		} else if m > 1440 {
			m = 1440
		}
		set.DaemonIdleMinutes = m
	}
	if h, ok := s.host.(updatePrefs); ok {
		if p.AutoCheckUpdates != nil {
			h.SetAutomaticChecks(*p.AutoCheckUpdates)
		}
		if p.AutoDownloadUpdates != nil {
			h.SetAutomaticDownloads(*p.AutoDownloadUpdates)
		}
	}
	if p.Detail != nil {
		set.Detail = *p.Detail
	}
	if p.Suggestions != nil {
		set.NoSuggestions = !*p.Suggestions
	}
	str(&set.NotifyWhen, p.NotifyWhen)
	quiet("wait", p.NotifyWait)
	quiet("done", p.NotifyDone)
	quiet("fail", p.NotifyFail)
	quiet("badge", p.Badge)
	flag(&set.PreventSleep, p.PreventSleep)
	str(&set.Theme, p.Theme)
	if p.DefaultEngine != nil && *p.DefaultEngine != set.DefaultEngine {
		set.DefaultEngine, set.EngineModel = *p.DefaultEngine, ""
	}
	str(&set.EngineModel, p.EngineModel)
	if p.Terminal != nil {
		set.Terminal = *p.Terminal
		set.Terminal = terminalStyle(&set)
	}
	str(&set.TextSize, p.TextSize)
	flag(&set.ReduceMotion, p.ReduceMotion)
	if p.CodeTheme != nil && (*p.CodeTheme == "" || *p.CodeTheme == "github" || *p.CodeTheme == "none") {
		set.CodeTheme = *p.CodeTheme
	}
	if p.Language != nil && (*p.Language == "" || *p.Language == "zh-Hans" || *p.Language == "en") {
		set.Language = *p.Language
		setLanguage(set.Language)
	}
	if p.ReturnKey != nil && (*p.ReturnKey == "" || *p.ReturnKey == "newline") {
		set.ReturnKey = *p.ReturnKey
	}
	if p.SidebarWidth != nil {
		set.SidebarWidth = max(0, min(480, *p.SidebarWidth))
	}
	if p.Overview != nil {
		set.Overview = *p.Overview
	}
	if p.InspectorWidth != nil {
		set.InspectorWidth = max(0, min(2000, *p.InspectorWidth))
	}
	if p.Accent != nil && slices.Contains(accents, *p.Accent) {
		set.Accent = *p.Accent
	}
	str(&set.Mode, p.Mode)
	if i := p.RemoveRule; i != nil && *i >= 0 && *i < len(set.Rules) {
		set.Rules = slices.Delete(set.Rules, *i, *i+1)
	}
	cmds, err := s.c.SaveSettings(set)
	if err != nil {
		return nil, err
	}
	if !s.fresh() {
		return cmds, nil
	}
	cur := s.c.Current
	if p.DefaultEngine != nil && cur.Engine != set.DefaultEngine {
		next, err := s.c.ReplaceFreshEngine(set.DefaultEngine, set.EngineModel)
		s.movingFresh = err == nil
		return append(cmds, next...), err
	}

	// An external agent owns its account, model and reasoning options.
	// Choosing an Ogma account can be an intermediate step in the menu.
	u := proto.SessionUpdate{Mode: p.Mode}
	if cur.Engine != "" && cur.Engine == set.DefaultEngine {
		u.Model = p.EngineModel
	}
	if cur.Engine == "" {
		if p.Account != nil || (p.Model != nil && set.Account != "") {
			u.Account = &set.Account
		}
		if p.Model != nil || p.Account != nil {
			u.Model = &set.Model
		}
		u.Effort = p.Effort
	}
	if u.Account != nil || u.Model != nil || u.Effort != nil || u.Mode != nil {
		if next, err := s.c.Update(u); err == nil {
			cmds = append(cmds, next...)
		}
	}
	return cmds, nil
}
