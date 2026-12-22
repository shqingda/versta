package proto

// BuiltinAgent describes an external agent Versta knows how to run. Protected
// agents (Claude Code, Antigravity) run only after the user turns them on, and
// are never run for versions, models or quota.
type BuiltinAgent struct {
	ID   string
	Name string
	// Binary is the command looked up on PATH when no path is set.
	Binary string
	// Args are passed when the user has set none.
	Args      []string
	Protected bool
	// Install is a command the user may run in a terminal; Login says how to
	// sign in; Docs is the vendor's page. Shown, never run by Versta.
	Install string
	Login   string
	Docs    string
}

// BuiltinAgents are listed in this order in Settings › Agents.
var BuiltinAgents = []BuiltinAgent{
	{ID: "codex", Name: "Codex", Binary: "codex", Install: "npm install -g @openai/codex", Login: "codex login", Docs: "https://developers.openai.com/codex/cli"},
	{ID: "pi", Name: "Pi", Binary: "pi", Install: "npm install -g @mariozechner/pi-coding-agent", Login: "pi"},
	{ID: "opencode", Name: "OpenCode", Binary: "opencode", Install: "curl -fsSL https://opencode.ai/install | bash", Login: "opencode auth login", Docs: "https://opencode.ai/docs"},
	{ID: "grok", Name: "Grok Build", Binary: "grok", Login: "grok login"},
	{ID: "claude", Name: "Claude Code", Binary: "claude", Protected: true, Install: "curl -fsSL https://claude.ai/install.sh | bash", Login: "claude", Docs: "https://docs.claude.com/en/docs/claude-code/overview"},
	{ID: "agy", Name: "Antigravity", Binary: "agy", Args: []string{"acp"}, Protected: true, Login: "agy acp --login", Docs: "https://antigravity.google/docs/cli/acp"},
	{ID: "dsh", Name: "DeepSeek Harness", Binary: "dsh", Args: []string{"--profile", "acp"}, Install: "npm install -g @deepseek-ai/dsh", Login: "dsh"},
}

// Builtin returns the built-in agent with this id.
func Builtin(id string) (BuiltinAgent, bool) {
	for _, a := range BuiltinAgents {
		if a.ID == id {
			return a, true
		}
	}
	return BuiltinAgent{}, false
}

// NewAgent is an agent the user has not set up. A built-in one is on wherever
// it is installed; a protected one only once the user turns it on.
func NewAgent(id string) ExternalAgent {
	b, ok := Builtin(id)
	return ExternalAgent{ID: id, Enabled: ok && !b.Protected}
}
