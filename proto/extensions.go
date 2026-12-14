package proto

// 扩展：MCP、技能、Hook 和插件。

// MCP servers: MethodMCPList says how each configured one is for a
// folder; MethodMCPTrust lets a folder's .mcp.json server run, or stops
// it. EventMCP, sent to every client, says a server connected or failed.
const (
	MethodMCPList   = "mcp.list"   // MCPQuery → MCPList
	MethodMCPTrust  = "mcp.trust"  // MCPTrust → MCPList
	MethodMCPSave   = "mcp.save"   // MCPSave → MCPList
	MethodMCPRemove = "mcp.remove" // MCPRemove → MCPList
	// MethodMCPRetry connects to a server again: MCPRef → MCPList.
	MethodMCPRetry = "mcp.retry"
	// MethodMCPLogin signs in to a remote server in the browser and
	// connects again: MCPRef → MCPList.
	MethodMCPLogin    = "mcp.login"
	MethodSkillSave   = "skill.save"   // SkillSave → MCPList
	MethodSkillToggle = "skill.toggle" // SkillToggle → MCPList
	MethodSkillRemove = "skill.remove" // SkillRemove → MCPList
	EventMCP          = "mcp.changed"
)

type MCPSave struct {
	Cwd     string   `json:"cwd"`
	Name    string   `json:"name"`
	Project bool     `json:"project,omitempty"`
	Command string   `json:"command,omitempty"`
	Args    []string `json:"args,omitempty"`
	URL     string   `json:"url,omitempty"`
}

type MCPRemove struct {
	Cwd     string `json:"cwd"`
	Name    string `json:"name"`
	Project bool   `json:"project,omitempty"`
}

type SkillSave struct {
	Cwd         string `json:"cwd"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Body        string `json:"body,omitempty"`
	Project     bool   `json:"project,omitempty"`
	Source      string `json:"source,omitempty"`
}

type SkillToggle struct {
	Cwd     string `json:"cwd"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type SkillRemove struct {
	Cwd     string `json:"cwd"`
	Name    string `json:"name"`
	Project bool   `json:"project,omitempty"`
}

type MCPQuery struct {
	Cwd string `json:"cwd"`
}

type MCPTrust struct {
	Cwd   string `json:"cwd"`
	Name  string `json:"name"`
	Trust bool   `json:"trust"`
}

type MCPList struct {
	Servers []MCPServer `json:"servers"`
	Skills  []SkillInfo `json:"skills,omitempty"` // the folder's and the user's skills
	// Formatters format a file after the agent writes it: the folder's
	// .versta/formatters.json rules, then the built-in gofmt.
	Formatters []FormatterInfo `json:"formatters,omitempty"`
	// Agents are the built-in, plugin, user and folder agents: primary ones
	// lead a session, subagents take tasks and @name in a message.
	Agents []AgentInfo `json:"agents,omitempty"`
	// Commands are prompts kept as files: .versta/commands/*.md and
	// .claude/commands/*.md in the folder, then ~/.versta/commands.
	Commands []CommandInfo `json:"commands,omitempty"`
	// Resources are what connected servers offer for @server:uri.
	Resources []MCPResource `json:"resources,omitempty"`
	// Prompts are what connected servers offer for /server:name.
	Prompts []MCPPrompt `json:"prompts,omitempty"`
	Error   string      `json:"error,omitempty"` // a config file that did not read
}

// MCPResource is one resource a connected server listed.
type MCPResource struct {
	Server      string `json:"server"`
	URI         string `json:"uri"`
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// MCPPrompt is one prompt a connected server listed, for /server:name.
type MCPPrompt struct {
	Server      string   `json:"server"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Arguments   []string `json:"arguments,omitempty"`
}

// CommandInfo is a saved prompt the / menu offers; $ARGUMENTS in Body is
// where what the user types after it goes.
// FormatterInfo is one formatter rule.
type FormatterInfo struct {
	Name       string   `json:"name"`
	Command    []string `json:"command"`
	Extensions []string `json:"extensions"`
	Disabled   bool     `json:"disabled,omitempty"`
	BuiltIn    bool     `json:"builtIn,omitempty"`
}

// AgentInfo describes an agent for the composer and settings.
type AgentInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Mode        string `json:"mode"` // primary, subagent or all
	Model       string `json:"model,omitempty"`
	Hidden      bool   `json:"hidden,omitempty"`
	BuiltIn     bool   `json:"builtIn,omitempty"`
	Source      string `json:"source,omitempty"` // the file that defines it
}

type CommandInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Body        string `json:"body"`
}

// SkillInfo names a skill the / menu and settings offer.
type SkillInfo struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Dir         string `json:"dir,omitempty"`
	Body        string `json:"body,omitempty"`
	Project     bool   `json:"project,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

type MCPServer struct {
	Name    string `json:"name"`
	Project bool   `json:"project,omitempty"` // from the folder's .mcp.json
	Target  string `json:"target"`            // the command or URL
	State   string `json:"state"`             // untrusted, connecting, ok, fail, auth
	Error   string `json:"error,omitempty"`
	// LoginURL is the page of a sign-in under way, to open it again.
	LoginURL string   `json:"loginUrl,omitempty"`
	Tools    []string `json:"tools,omitempty"`
	Logs     []string `json:"logs,omitempty"`
}

// MCPRef names a server of a folder.
type MCPRef struct {
	Cwd  string `json:"cwd"`
	Name string `json:"name"`
}

// HookEntry is one hook rule shown and edited in the Hooks UI.
type HookEntry struct {
	Event    string `json:"event"` // PreToolUse, PostToolUse, Stop
	Matcher  string `json:"matcher,omitempty"`
	Command  string `json:"command"`
	Project  bool   `json:"project,omitempty"`
	Source   string `json:"source,omitempty"`
	Editable bool   `json:"editable,omitempty"`
	// Untrusted is a project's hook that runs once the user allows it.
	Untrusted bool `json:"untrusted,omitempty"`
}

// HookTrust allows a project's hook, named by what the user was shown.
type HookTrust struct {
	Cwd     string `json:"cwd"`
	Event   string `json:"event"`
	Matcher string `json:"matcher,omitempty"`
	Command string `json:"command"`
}

type HooksQuery struct {
	Cwd string `json:"cwd"`
}

type HooksList struct {
	Hooks []HookEntry `json:"hooks"`
	Error string      `json:"error,omitempty"`
}

type HooksSave struct {
	Cwd     string      `json:"cwd"`
	Project bool        `json:"project"`
	Hooks   []HookEntry `json:"hooks"`
}

// PluginInfo is an installed plugin package bundling skills, hooks, commands, or MCP servers.
type PluginInfo struct {
	Name        string   `json:"name"`
	Version     string   `json:"version,omitempty"`
	Description string   `json:"description,omitempty"`
	Author      string   `json:"author,omitempty"`
	Dir         string   `json:"dir,omitempty"`
	Project     bool     `json:"project,omitempty"`
	Enabled     bool     `json:"enabled"`
	Skills      int      `json:"skills,omitempty"`
	Hooks       int      `json:"hooks,omitempty"`
	MCPServers  []string `json:"mcpServers,omitempty"`
}

type PluginList struct {
	Plugins []PluginInfo `json:"plugins"`
	Error   string       `json:"error,omitempty"`
}

type PluginInstall struct {
	Cwd     string `json:"cwd"`
	Source  string `json:"source"`
	Project bool   `json:"project,omitempty"`
}

type PluginToggle struct {
	Cwd     string `json:"cwd"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

type PluginRemove struct {
	Cwd  string `json:"cwd"`
	Name string `json:"name"`
}
