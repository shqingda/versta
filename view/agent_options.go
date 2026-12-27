package view

import (
	"slices"
	"strings"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

// 选择 Agent：有哪些可用，各自登录了哪些供应商，以及换过去。

// AgentOption is an agent to switch to. One without models of its own runs
// those of the providers it is signed in to; for Ogma these are its accounts.
type AgentOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Providers are there when the agent tells them;
	// Provider is the one the agent starts with.
	Providers []AgentProvider `json:"providers,omitempty"`
	Provider  string          `json:"provider,omitempty"`
	// SignIn says that it can do nothing before a sign-in.
	SignIn bool `json:"signIn,omitempty"`
}

type AgentProvider struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Model is the one it starts with.
	Model string `json:"model,omitempty"`
}

func (s *Store) agentOptions() []AgentOption {
	out := []AgentOption{}
	for _, o := range s.engineOptions() {
		a := AgentOption{ID: o.ID, Name: o.Name, SignIn: s.signedOut(o.ID)}
		if o.ID == "" {
			if len(s.c.Accounts) > 0 {
				a.Provider = s.account()
				for _, x := range s.c.Accounts {
					a.Providers = append(a.Providers, AgentProvider{ID: x.ID, Name: or(x.Name, x.ID)})
				}
			}
		} else if !a.SignIn {
			models := s.models["engine:"+o.ID]
			a.Providers = s.providersOf(models)
			if len(a.Providers) > 0 {
				a.Provider = startProvider(models, "")
			}
		}
		out = append(out, a)
	}
	return out
}

// signedOut tells whether the agent said that it needs a sign-in. One that
// said nothing yet counts as signed in.
func (s *Store) signedOut(engine string) bool {
	if engine == "" {
		return s.c.Phase == client.Ready && s.c.Accounts != nil && len(s.c.Accounts) == 0 && s.c.AccountsErr == ""
	}
	return s.c.SignedOut["engine:"+engine]
}

// modelProvider is the provider a model names itself after: "kimi/k3".
func modelProvider(model string) string {
	p, _, ok := strings.Cut(model, "/")
	if !ok {
		return ""
	}
	return p
}

// startProvider is the provider of model, or of what the agent runs unasked.
func startProvider(models []proto.Model, model string) string {
	if model == "" {
		for _, m := range models {
			if m.Default {
				return modelProvider(m.ID)
			}
		}
		// None is marked: it is known only when they are all of one.
		for _, m := range models {
			if modelProvider(m.ID) != modelProvider(models[0].ID) {
				return ""
			}
		}
		if len(models) > 0 {
			model = models[0].ID
		}
	}
	return modelProvider(model)
}

// providersOf are the providers of the models, none when the models do not tell.
func (s *Store) providersOf(models []proto.Model) []AgentProvider {
	var out []AgentProvider
	at := map[string]int{}
	for _, m := range models {
		id := modelProvider(m.ID)
		if id == "" {
			return nil
		}
		i, ok := at[id]
		if !ok {
			i = len(out)
			at[id] = i
			out = append(out, AgentProvider{ID: id, Name: s.providerName(id), Model: m.ID})
		}
		if m.Default {
			out[i].Model = m.ID
		}
	}
	return out
}

// providerNames are those Ogma, which knows most of them, does not tell or
// calls otherwise.
var providerNames = map[string]string{
	"xai": "xAI", "openai": "OpenAI", "anthropic": "Anthropic", "openai-codex": "ChatGPT", "github-copilot": "GitHub Copilot", "opencode": "OpenCode Zen", "opencode-go": "OpenCode Go",
	"kimi-coding": "Kimi", "kimi-for-coding": "Kimi", "moonshotai": "Moonshot", "moonshotai-cn": "Moonshot CN",
	"zai": "GLM", "zai-coding-plan": "GLM", "zhipuai": "GLM CN", "zhipuai-coding-plan": "GLM CN",
	"alibaba": "Qwen", "alibaba-cn": "Qwen CN", "qwen": "Qwen", "google-vertex": "Google Vertex", "amazon-bedrock": "Amazon Bedrock",
}

func (s *Store) providerName(id string) string {
	if n := providerNames[id]; n != "" {
		return n
	}
	for _, p := range s.c.Providers {
		if p.ID == id && p.Name != "" {
			return p.Name
		}
	}
	return id
}

// ofProvider are the models to pick from beside model: those of its provider.
func ofProvider(models []proto.Model, model string) []proto.Model {
	p := startProvider(models, model)
	if p == "" {
		return models
	}
	return slices.DeleteFunc(slices.Clone(models), func(m proto.Model) bool { return modelProvider(m.ID) != p })
}

// listedAgents are the agents asked for their models without being in use.
// Protected ones never are, and others only while they are.
var listedAgents = []string{"codex", "grok", "pi", "opencode"}

// loadAgents reads what the agents to choose from offer now: signing in or
// out happens outside Versta. The daemon has it at hand when nothing changed.
func (s *Store) loadAgents() []proto.Command {
	if s.c.Phase != client.Ready || s.models == nil {
		return nil
	}
	var cmds []proto.Command
	for _, a := range s.engines() {
		if a.Enabled && slices.Contains(listedAgents, a.ID) {
			s.refreshEngine(a.ID)
			cmds = append(cmds, s.requestModels("engine:"+a.ID)...)
		}
	}
	return cmds
}

// LoadAgents is called when a menu of agents opens.
func (v *Versta) LoadAgents() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.loadAgents(), nil })
}

// agentPick is what a session with the agent and provider starts with.
func (s *Store) agentPick(id, provider string) (proto.SessionCreate, error) {
	req := proto.SessionCreate{Engine: id}
	if provider == "" {
		return req, nil
	}
	if id == "" {
		for _, a := range s.c.Accounts {
			if a.ID == provider {
				req.Account, req.Model = a.ID, s.accountModel(a)
				return req, nil
			}
		}
		return req, errNoRequest
	}
	for _, p := range s.providersOf(s.models["engine:"+id]) {
		if p.ID == provider {
			req.Model = p.Model
			return req, nil
		}
	}
	return req, errNoRequest
}

// SwitchAgent has the open conversation go on with the agent and provider: a
// new one in its folder when the agent is another.
func (v *Versta) SwitchAgent(id, provider string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.switchAgent(id, provider) })
}

func (s *Store) switchAgent(id, provider string) ([]proto.Command, error) {
	cur := s.c.Current
	var cmds []proto.Command
	var err error
	if cur == nil || cur.Engine != id {
		cmds, err = s.newWithEngine("", id, provider)
	} else {
		cmds, err = s.switchProvider(provider)
	}
	if err != nil || !s.signedOut(id) {
		return cmds, err
	}
	more, err := s.signInAgent(id)
	return append(cmds, more...), err
}

// switchProvider keeps the conversation and its agent.
func (s *Store) switchProvider(provider string) ([]proto.Command, error) {
	cur := s.c.Current
	if provider == "" {
		return nil, nil
	}
	if cur.Engine == "" {
		if provider == or(cur.Account, s.account()) {
			return nil, nil
		}
		return s.switchAccount(provider)
	}
	if provider == startProvider(s.models["engine:"+cur.Engine], cur.Model) {
		return nil, nil
	}
	req, err := s.agentPick(cur.Engine, provider)
	if err != nil {
		return nil, err
	}
	return s.c.Update(proto.SessionUpdate{Model: &req.Model})
}

// NewWithAgent starts a new conversation in the folder cwd, "" for the
// current one, with the agent and provider.
func (v *Versta) NewWithAgent(cwd, id, provider string) error {
	return v.s.act(func() ([]proto.Command, error) {
		cmds, err := v.s.newWithEngine(cwd, id, provider)
		if err != nil || !v.s.signedOut(id) {
			return cmds, err
		}
		more, err := v.s.signInAgent(id)
		return append(cmds, more...), err
	})
}

func (s *Store) newWithEngine(cwd, id, provider string) ([]proto.Command, error) {
	req, err := s.agentPick(id, provider)
	if err != nil {
		return nil, err
	}
	keepComposer := s.fresh() || (cwd == "" && s.c.Current != nil)
	if cwd == "" && s.c.Current != nil {
		cwd = s.c.Current.Cwd
	}
	cmds, err := s.newChat(cwd, &req)
	if err == nil && len(cmds) == 0 {
		return s.switchProvider(provider) // it is open already
	}
	s.movingFresh = keepComposer && err == nil && len(cmds) > 0
	return cmds, err
}

// signInHomes are the folders an agent of the user's settings may keep its
// sign-in in: the one in the terminal has to go to the same.
var signInHomes = []string{"CODEX_HOME", "GROK_HOME", "PI_CODING_AGENT_DIR", "XDG_DATA_HOME", "XDG_CONFIG_HOME"}

// signInCommand is what signs in to the agent, for the user's shell.
func (s *Store) signInCommand(id string) string {
	for _, a := range s.engines() {
		if a.ID != id || a.Login == "" {
			continue
		}
		cmd := a.Login
		if a.CustomPath != "" {
			_, args, _ := strings.Cut(a.Login, " ")
			cmd = strings.TrimSpace(shellQuote(a.CustomPath) + " " + args)
		}
		for _, kv := range slices.Backward(a.Env) {
			if k, val, ok := strings.Cut(kv, "="); ok && slices.Contains(signInHomes, k) {
				cmd = k + "=" + shellQuote(val) + " " + cmd
			}
		}
		return cmd
	}
	return ""
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// SignInAgent opens what signs in to the agent: the accounts of Ogma, or a
// terminal with the agent's own command typed in, which the user runs.
func (v *Versta) SignInAgent(id string) error {
	err := v.s.act(func() ([]proto.Command, error) { return v.s.signInAgent(id) })
	if h, ok := v.s.host.(interface{ ShowMain() }); ok && err == nil {
		h.ShowMain() // it may have been asked for in the settings window
	}
	return err
}

func (s *Store) signInAgent(id string) ([]proto.Command, error) {
	if id == "" {
		s.requestControl("add-account")
		return nil, nil
	}
	cmd := s.signInCommand(id)
	if cmd == "" || s.c.Current == nil {
		return nil, errNoRequest
	}
	s.page = PageSession
	s.c.InvalidateAgentQuota("engine:" + id)
	s.front(TabTerminal)
	var cmds []proto.Command
	if !s.insp.open {
		var err error
		if cmds, err = s.showInspector(true, s.insp.scope); err != nil {
			return nil, err
		}
	}
	if p := s.terms.layouts[s.c.Current.Cwd]; p != nil {
		if tab := s.signInTabs[id]; tab != "" && p.index(tab) >= 0 {
			if _, ok := s.terms.live.Load(tab); ok {
				return cmds, s.terminalAction("select", tab)
			}
		}
	}
	if err := s.terminalAction("new", ""); err != nil {
		return cmds, err
	}
	tab := s.terms.layouts[s.c.Current.Cwd].Active
	if s.signInTabs == nil {
		s.signInTabs = map[string]string{}
	}
	s.signInTabs[id] = tab
	if sh, ok := s.terms.live.Load(tab); ok {
		go typeAtPrompt(sh.(Shell), cmd)
	}
	return cmds, nil
}

// typeAtPrompt types text once the shell has shown its prompt: earlier, it
// would stand there twice.
func typeAtPrompt(sh Shell, text string) {
	var at int64
	quiet := 0
	for range 50 {
		time.Sleep(100 * time.Millisecond)
		_, next, exited, _, _ := sh.ReadSized(at)
		if exited {
			return
		}
		if next != at {
			at, quiet = next, 0
		} else if quiet++; at > 0 && quiet >= 4 {
			break
		}
	}
	_ = sh.Write(text)
}

// signInWait is how soon a sign-in in the terminal shows.
const signInWait = 3 * time.Second

// awaitSignIn has the agent in use asked again while it is signed out.
func (s *Store) awaitSignIn() bool {
	if !s.signInDue() || s.now().Before(s.signInAt) {
		return false
	}
	s.signInAt = s.now().Add(signInWait)
	delete(s.modelsAsked, "engine:"+s.c.Current.Engine)
	return true
}

// signInDue is whether the agent in use is signed out.
func (s *Store) signInDue() bool {
	cur := s.c.Current
	return cur != nil && cur.Engine != "" && s.signedOut(cur.Engine)
}
