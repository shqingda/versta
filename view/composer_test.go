package view

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

var png = []byte("\x89PNG\r\n\x1a\n and the rest")

// composing is a store with a session open and a kernel that can do all.
func composing(t *testing.T) *Store {
	t.Helper()
	s := NewStore(t.TempDir(), nil, func(Patch) {})
	s.c.Receive(proto.Frame{Type: proto.FrameReady, Version: proto.Version, Capabilities: proto.AllCapabilities()})
	s.c.Phase = client.Ready
	s.c.Settings = &proto.Settings{}
	s.c.Current = &proto.Session{ID: "s", Cwd: s.c.Cwd}
	return s
}

// prompt is the prompt the commands send.
func prompt(t *testing.T, cmds []proto.Command, err error) proto.Prompt {
	t.Helper()
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodPrompt {
		t.Fatalf("%+v, %v", cmds, err)
	}
	var p proto.Prompt
	b, _ := json.Marshal(cmds[0].Params)
	if err := json.Unmarshal(b, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// Return, while a turn runs, does what the settings say, and the composer
// says the same.
func TestReturnWhileBusy(t *testing.T) {
	s := composing(t)
	sent := func() bool {
		t.Helper()
		cmds, err := s.submit("more", "")
		return prompt(t, cmds, err).Steer
	}
	s.c.Settings.EnterSteers = true
	if sent() {
		t.Error("steered with no turn running")
	}
	s.c.Busy = true
	if !sent() {
		t.Error("the setting did nothing")
	}
	steers := s.composer().Placeholder
	s.c.Settings.EnterSteers = false
	if sent() {
		t.Error("steered though Return queues")
	}
	if queues := s.composer().Placeholder; queues == steers || queues == "" {
		t.Errorf("the composer says %q either way", queues)
	}
}

func TestSideAnswer(t *testing.T) {
	s := composing(t)
	if s.composer().Side != nil {
		t.Fatal("an answer to nothing")
	}
	cmds, err := s.submit("/btw why?", "")
	if err != nil || len(cmds) != 1 {
		t.Fatalf("%+v, %v", cmds, err)
	}
	if got := s.composer().Side; got == nil || *got != (SideView{Question: "why?"}) {
		t.Fatalf("%+v", got)
	}
	s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmds[0].ID, Result: json.RawMessage(`{"answer":"because"}`)})
	if got := s.composer().Side; got == nil || got.Answer != "because" {
		t.Fatalf("%+v", got)
	}
	s.c.Current = &proto.Session{ID: "other"}
	if s.composer().Side != nil {
		t.Error("the answer shows in another session")
	}
}

// files is a host whose user picks these.
type files struct {
	Host
	picked []string
}

func (f files) ChooseFiles(context.Context) ([]string, error) { return f.picked, nil }
func (files) Version() string                                 { return "" }

func TestAttachments(t *testing.T) {
	s := composing(t)
	shot, code := filepath.Join(s.c.Cwd, "shot.png"), filepath.Join(s.c.Cwd, "src", "a.go")
	if err := os.MkdirAll(filepath.Dir(code), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, b := range map[string][]byte{shot: png, code: []byte("package a")} {
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.host = files{picked: []string{shot, code, filepath.Dir(code)}}
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	v := &Versta{s: s}
	go func() {
		for range 2 {
			select {
			case <-t.Context().Done():
				return
			case cmds := <-s.out:
				cmd := cmds[0]
				s.call(func() { s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID}) })
			}
		}
	}()
	if _, err := v.AttachFiles(t.Context(), "stale"); err == nil {
		t.Fatal("picked files crossed sessions")
	}
	if err := v.AttachImage("stale", "notes.txt", "aGVsbG8="); err == nil || len(s.c.DraftImages) != 0 {
		t.Fatal("late drop crossed sessions")
	}
	mention, err := v.AttachFiles(t.Context(), "s")
	if err != nil || !reflect.DeepEqual(mention, []string{"src"}) {
		t.Fatalf("%q, %v", mention, err)
	}
	if err := v.AttachImage("s", "notes.txt", "aGVsbG8="); err != nil {
		t.Fatalf("ordinary file should be persisted as attachment: %v", err)
	}
	if _, err := addAttachment(nil, "big.png", append(png, make([]byte, maxAttached)...)); err == nil {
		t.Error("more than a line holds was attached")
	}
	var got []Attachment
	s.call(func() { got = s.composer().Attachments })
	if len(got) != 3 || got[0].Name != "shot.png" || got[0].Kind != "image" || got[1].Name != "a.go" || got[1].Kind != "file" || got[2].Name != "notes.txt" || got[2].Kind != "file" {
		t.Fatalf("%+v", got)
	}

	// Attachments make a prompt without words, and go into the running turn too.
	var cmds []proto.Command
	var submitErr error
	s.call(func() {
		s.c.Busy, s.c.Settings.EnterSteers = true, true
		cmds, submitErr = s.submit("", "")
	})
	p := prompt(t, cmds, submitErr)
	if !p.Steer || len(p.Images) != 3 || p.Images[0].MediaType != "image/png" || p.Images[1].IsImage() || p.Images[2].IsImage() {
		t.Fatalf("%+v", p)
	}
	var remaining int
	s.call(func() {
		s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmds[0].ID})
		remaining = len(s.composer().Attachments)
	})
	if remaining != 0 {
		t.Error("the attachments would go twice")
	}
}

// A skill picked in the / menu is followed, with what was typed after it.
func TestSkillCommand(t *testing.T) {
	s := composing(t)
	s.c.MCP = &proto.MCPList{
		Skills:   []proto.SkillInfo{{Name: "ship", Dir: "/skills/ship"}},
		Commands: []proto.CommandInfo{{Name: "deploy", Description: "Deploy target", Body: "Deploy $1 with args: $ARGUMENTS"}},
		Prompts:  []proto.MCPPrompt{{Server: "gh", Name: "pr", Description: "Summarize PR $1"}},
	}
	cmds, err := s.submit("/ship to staging", "")
	if p := prompt(t, cmds, err); !strings.Contains(p.Text, "/skills/ship/SKILL.md") || !strings.HasSuffix(p.Text, "to staging") {
		t.Errorf("%q", p.Text)
	}
	cmds, err = s.submit("/deploy prod --dry", "")
	if p := prompt(t, cmds, err); p.Text != "Deploy prod with args: prod --dry" {
		t.Errorf("custom command expansion: %q", p.Text)
	}
	cmds, err = s.submit("/gh:pr 42", "")
	if p := prompt(t, cmds, err); p.Text != "Summarize PR 42" {
		t.Errorf("MCP prompt expansion: %q", p.Text)
	}
}

func TestProviders(t *testing.T) {
	s := composing(t)
	s.c.Providers = []proto.Provider{
		{ID: "anthropic", Name: "Anthropic", Key: true},
		{ID: "openai", Name: "OpenAI", SignIn: true, Key: true},
	}
	got := s.providers()
	if len(got) != 2 || got[0].ID != "openai" || len(got[0].Logins) != 1 || len(got[1].Logins) != 0 || !got[1].Key {
		t.Errorf("%+v", got)
	}
}

// Accounts and models both have slashes in their names.
func TestRefOf(t *testing.T) {
	s := composing(t)
	s.c.Accounts = []proto.Account{{ID: "openrouter"}, {ID: "openrouter/work"}}
	for key, want := range map[string]proto.ModelRef{
		"openrouter/z-ai/glm":      {Account: "openrouter", Model: "z-ai/glm"},
		"openrouter/work/z-ai/glm": {Account: "openrouter/work", Model: "z-ai/glm"},
		"gone/m":                   {Account: "gone", Model: "m"},
	} {
		if got := s.refOf(key); got == nil || *got != want {
			t.Errorf("%s: %+v", key, got)
		}
	}
}

// A proposed plan is read, not looked for in the fold of the turn's steps.
func TestProposedPlan(t *testing.T) {
	s := composing(t)
	s.c.Turns = []client.Turn{{Seq: 1, Done: true}}
	s.c.Entries = []*client.Entry{
		{Key: 1, Role: client.User, Text: "plan it"},
		{Key: 2, Role: client.Tool, Text: "read_file", CallID: "a", Done: true},
		{Key: 3, Role: client.Tool, Text: "submit_plan", CallID: "b", Done: true, Args: json.RawMessage(`{"title":"Move it","steps":["Read","Write\nand check"],"validation":"go test"}`)},
		{Key: 4, Role: client.Assistant, Text: "Over to you.", Done: true},
	}
	var plan *Item
	for _, it := range s.items() {
		if strings.Contains(it.Text, "Move it") {
			plan = &it
		}
	}
	if plan == nil || plan.Kind != ItemAgentMessage || plan.Parent != "" || !strings.Contains(plan.Text, "2. Write\n   and check") || !strings.Contains(plan.Text, "go test") {
		t.Fatalf("%+v", plan)
	}
}

func TestSetModelExternalEngine(t *testing.T) {
	s := composing(t)
	s.out = make(chan []proto.Command, 4)
	s.c.Accounts = []proto.Account{{ID: "openai", Name: "OpenAI"}}
	s.c.Settings = &proto.Settings{Account: "openai", Model: "gpt-5"}
	s.c.Current = &proto.Session{ID: "ext-1", Engine: "grok", Cwd: t.TempDir()}
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)

	v := &Versta{s: s}
	if err := v.SetModel("grok-4.7"); err != nil {
		t.Fatalf("SetModel on external engine: %v", err)
	}
	sent := <-s.out
	if len(sent) != 1 || sent[0].Method != proto.MethodSessionUpdate {
		t.Fatalf("expected single session.update command, got %+v", sent)
	}
	b, _ := json.Marshal(sent[0].Params)
	var upd proto.SessionUpdate
	if err := json.Unmarshal(b, &upd); err != nil {
		t.Fatal(err)
	}
	if upd.Account != nil {
		t.Fatalf("external engine SetModel must not set Account, got %q", *upd.Account)
	}
	if upd.Model == nil || *upd.Model != "grok-4.7" {
		t.Fatalf("expected Model=grok-4.7, got %+v", upd)
	}
}

func TestPickersMatchesPrefixedOgmaModelID(t *testing.T) {
	s := composing(t)
	s.c.Accounts = []proto.Account{{ID: "openai", Name: "OpenAI"}}
	s.models = map[string][]proto.Model{
		"openai": {
			{ID: "openai/gpt-4.1", Name: "GPT-4.1"},
			{ID: "openai/gpt-6-sol", Name: "GPT-6 Sol"},
			{ID: "openai/gpt-6-luna", Name: "GPT-6 Luna"},
		},
	}
	s.c.Current = &proto.Session{ID: "s1", Account: "openai", Model: "gpt-6-sol", Cwd: t.TempDir()}
	v := s.current(*s.c.Current)
	if v.Model != "GPT-6 Sol" || v.ModelID != "openai/gpt-6-sol" {
		t.Fatalf("expected GPT-6 Sol (openai/gpt-6-sol), got %q (%q)", v.Model, v.ModelID)
	}
	s.c.Current.Model = "gpt-6-luna"
	v2 := s.current(*s.c.Current)
	if v2.Model != "GPT-6 Luna" || v2.ModelID != "openai/gpt-6-luna" {
		t.Fatalf("expected GPT-6 Luna (openai/gpt-6-luna), got %q (%q)", v2.Model, v2.ModelID)
	}
}

func TestMultiProviderOgmaModelSwitch(t *testing.T) {
	s := composing(t)
	s.out = make(chan []proto.Command, 8)
	s.c.Accounts = []proto.Account{
		{ID: "openai", Provider: "openai", Name: "OpenAI"},
		{ID: "xai", Provider: "xai", Name: "xAI"},
	}
	s.c.Current = &proto.Session{ID: "s1", Account: "openai", Model: "gpt-6-sol", Cwd: t.TempDir()}

	// keepModels requests "*" when multiple providers are signed in.
	cmds := s.keepModels()
	if len(cmds) == 0 || cmds[len(cmds)-1].Method != proto.MethodModels {
		t.Fatalf("expected MethodModels command, got %+v", cmds)
	}
	// Simulate "*" response containing both openai and xai models.
	s.c.ModelsFor = "*"
	s.c.Models = []proto.Model{
		{ID: "openai/gpt-6-sol", Name: "GPT-6 Sol"},
		{ID: "xai/grok-4", Name: "Grok 4"},
	}
	s.keepModels()

	v := s.current(*s.c.Current)
	if len(v.Models) != 1 || v.Models[0].ID != "openai/gpt-6-sol" {
		t.Fatalf("model picker should only show active provider models, got %+v", v.Models)
	}
	app := s.appView()
	if app.AccountID != "openai" || len(app.Accounts) != 2 {
		t.Fatalf("expected 2 accounts in appView footer, got accountId=%q accounts=%+v", app.AccountID, app.Accounts)
	}

	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	versta := &Versta{s: s}
	if err := versta.SetAccount("xai"); err != nil {
		t.Fatalf("SetAccount(xai): %v", err)
	}
	sent := <-s.out
	if len(sent) == 0 || sent[0].Method != proto.MethodSessionUpdate {
		t.Fatalf("expected session.update, got %+v", sent)
	}
	b, _ := json.Marshal(sent[0].Params)
	var upd proto.SessionUpdate
	if err := json.Unmarshal(b, &upd); err != nil {
		t.Fatal(err)
	}
	if upd.Account == nil || *upd.Account != "xai" || upd.Model == nil || *upd.Model != "grok-4" {
		t.Fatalf("expected switch to Account=xai Model=grok-4, got %+v", upd)
	}
	// Switching back to openai restores the model picked there, and the effort
	// this session had. What new sessions start with stays as it is.
	s.c.Settings.RecentModels = []string{"openai/gpt-6-sol", "xai/grok-4.6"}
	s.c.Settings.Effort = "medium"
	s.sessionEfforts = map[sessionAccount]string{{s.c.Current.ID, "openai"}: "high"}
	s.c.Current.Account, s.c.Current.Model, s.c.Current.Effort = "xai", "grok-4.6", "low"
	if err := versta.SetAccount("openai"); err != nil {
		t.Fatalf("SetAccount(openai): %v", err)
	}
	sent2 := <-s.out
	b2, _ := json.Marshal(sent2[0].Params)
	var upd2 proto.SessionUpdate
	if err := json.Unmarshal(b2, &upd2); err != nil {
		t.Fatal(err)
	}
	if upd2.Account == nil || *upd2.Account != "openai" || upd2.Model == nil || *upd2.Model != "gpt-6-sol" || upd2.Effort == nil || *upd2.Effort != "high" {
		t.Fatalf("expected switch back to remember openai/gpt-6-sol effort=high, got %+v", upd2)
	}
	if had := s.sessionEfforts[sessionAccount{s.c.Current.ID, "xai"}]; had != "low" || s.c.Settings.Effort != "medium" {
		t.Fatalf("left xai with %q, new sessions with %q", had, s.c.Settings.Effort)
	}
	// Another session has no such past.
	s.c.Current.ID = "other"
	s.c.Current.Account = "xai"
	if err := versta.SetAccount("openai"); err != nil {
		t.Fatal(err)
	}
	b3, _ := json.Marshal((<-s.out)[0].Params)
	var upd3 proto.SessionUpdate
	_ = json.Unmarshal(b3, &upd3)
	if upd3.Effort == nil || *upd3.Effort != "medium" {
		t.Fatalf("%+v", upd3)
	}
}

// An effort picked in a session is that session's: new ones go on starting
// with the one from the settings.
func TestEffortStaysInSession(t *testing.T) {
	s := composing(t)
	s.c.Settings.Effort = "high"
	go func() {
		for fn := range s.jobs {
			fn()
		}
	}()
	defer close(s.jobs)
	if err := (&Versta{s: s}).SetEffort("low"); err != nil {
		t.Fatal(err)
	}
	sent := <-s.out
	if len(sent) != 1 || sent[0].Method != proto.MethodSessionUpdate || s.c.Settings.Effort != "high" {
		t.Fatalf("%+v, settings %q", sent, s.c.Settings.Effort)
	}
}

func TestSwitchAgentKeepsProject(t *testing.T) {
	for _, target := range []string{"codex", ""} {
		s := composing(t)
		s.c.Settings.DefaultEngine = "codex"
		s.c.Current.Empty = true
		if target == "" {
			s.c.Current.Engine = "codex"
		}
		cwd := s.c.Current.Cwd
		cmds, err := s.newWithEngine("", target, "")
		if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodSessionCreate {
			t.Fatalf("switch to %q: %v %v", target, cmds, err)
		}
		var create proto.SessionCreate
		if err := json.Unmarshal(cmds[0].Params, &create); err != nil || create.Cwd != cwd || create.Engine != target {
			t.Fatalf("switch to %q in %q: %+v %v", target, cwd, create, err)
		}
	}
}

func TestMoveFreshKeepsChosenAgent(t *testing.T) {
	for _, engine := range []string{"codex", ""} {
		s := composing(t)
		s.c.Current.Engine = engine
		if engine == "" {
			s.c.Settings.DefaultEngine = "codex"
		}
		dir := t.TempDir()
		cmds, err := s.moveFresh(dir)
		if err != nil || len(cmds) != 2 {
			t.Fatalf("move: %v %v", cmds, err)
		}
		var create proto.SessionCreate
		if err := json.Unmarshal(cmds[1].Params, &create); err != nil || create.Cwd != dir || create.Engine != engine {
			t.Fatalf("move with %q: %+v %v", engine, create, err)
		}
	}
}

func TestSwitchAgentFromConversationUsesOpenFolder(t *testing.T) {
	s := composing(t)
	s.c.Entries = []*client.Entry{{}}
	s.c.Cwd = t.TempDir()
	dir := s.c.Current.Cwd
	cmds, err := s.newWithEngine("", "codex", "")
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodSessionCreate || !s.movingFresh {
		t.Fatalf("switch: %v %v", cmds, err)
	}
	var create proto.SessionCreate
	if err := json.Unmarshal(cmds[0].Params, &create); err != nil || create.Cwd != dir || create.Engine != "codex" {
		t.Fatalf("wrong target: %+v %v", create, err)
	}
}

func TestNewWithEngineTargetsSelectedProject(t *testing.T) {
	s := composing(t)
	dir := t.TempDir()
	cmds, err := s.newWithEngine(dir, "codex", "")
	if err != nil || len(cmds) != 1 {
		t.Fatalf("new in project: %v %v", cmds, err)
	}
	var create proto.SessionCreate
	if err := json.Unmarshal(cmds[0].Params, &create); err != nil || create.Cwd != dir || create.Engine != "codex" {
		t.Fatalf("wrong project: %+v %v", create, err)
	}
}

func TestAgentPaletteSwitch(t *testing.T) {
	s := composing(t)
	agentsFound(t, "codex", "pi")
	s.c.Settings.External = []proto.ExternalAgent{{ID: "codex", Enabled: true}, {ID: "pi"}}
	s.pal = palette{open: true, query: "agent"}
	found := false
	for _, row := range s.paletteView().Rows {
		found = found || row.ID == "c:agent"
	}
	if !found {
		t.Fatal("missing switch agent command")
	}
	if _, err := s.runPalette("c:agent"); err != nil {
		t.Fatal(err)
	}
	list := s.paletteView()
	if list.Mode != "agents" || len(list.Rows) != 2 || list.Rows[0].Right != "✓" {
		t.Fatalf("agent rows: %+v", list)
	}
	s.pal.query = "CoDe"
	list = s.paletteView()
	if len(list.Rows) != 1 || list.Rows[0].ID != "agent:codex" {
		t.Fatalf("filtered agents: %+v", list)
	}
	dir := s.c.Current.Cwd
	cmds, err := s.runPalette(list.Rows[0].ID)
	if err != nil || len(cmds) != 1 || s.pal.open {
		t.Fatalf("agent switch: %v %v", cmds, err)
	}
	var create proto.SessionCreate
	if err := json.Unmarshal(cmds[0].Params, &create); err != nil || create.Cwd != dir || create.Engine != "codex" {
		t.Fatalf("%+v %v", create, err)
	}
}

// Words answer the request waiting only when they were written for it.
func TestWordsAnswerOnlyTheirRequest(t *testing.T) {
	s := composing(t)
	s.c.Busy = true
	s.c.Approvals = []proto.Approval{{ID: "ap"}}
	for _, answers := range []string{"", "gone"} {
		cmds, err := s.submit("next do this", answers)
		if p := prompt(t, cmds, err); p.Text != "next do this" {
			t.Errorf("sent %+v", p)
		}
	}
	cmds, err := s.submit("use bun", "ap")
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodApprovalRespond {
		t.Fatalf("%+v, %v", cmds, err)
	}
}

func TestEmptyReturnContinuesAnUnfinishedTurn(t *testing.T) {
	end := func(e proto.TurnEnd) *Store {
		s := composing(t)
		for i, ev := range []struct {
			kind string
			data any
		}{
			{proto.EventTurnStart, proto.TurnStart{Text: "go"}},
			{proto.EventTurnEnd, e},
		} {
			b, _ := json.Marshal(ev.data)
			s.c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Seq: int64(i + 1), SessionID: "s", Type: ev.kind, Data: b, At: time.Now()}})
		}
		s.c.Entries = append([]*client.Entry{{Key: 100, Role: client.User, Text: "go"}}, s.c.Entries...)
		s.c.Changes.Turns = []proto.ChangeTurn{{TurnSeq: s.c.Turns[0].Seq, Files: []proto.ChangeFile{{Path: "a.go"}}}}
		return s
	}
	continues := func(s *Store) bool {
		var v View
		s.projectSession(&v)
		if v.Composer.Continues != strings.Contains(v.Composer.Placeholder, "⏎") {
			t.Errorf("the hint does not say so: %+v", v.Composer)
		}
		return v.Composer.Continues
	}
	for name, x := range map[string]struct {
		end  proto.TurnEnd
		want bool
	}{
		"failed":       {proto.TurnEnd{Error: "HTTP 503"}, true},
		"disconnected": {proto.TurnEnd{Error: "connection reset"}, true},
		"steps":        {proto.TurnEnd{Limit: true}, true},
		"no reply":     {proto.TurnEnd{}, true},
		"stopped":      {proto.TurnEnd{Stopped: true}, false},
		"full":         {proto.TurnEnd{Error: "Current turn exceeds the context budget."}, false},
	} {
		if got := continues(end(x.end)); got != x.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	s := end(proto.TurnEnd{Error: "HTTP 503"})
	s.c.Queued = []proto.Queued{{ID: "q"}}
	if continues(s) {
		t.Error("continued past a queued prompt")
	}
	s.c.Queued, s.c.Busy = nil, true
	var v View
	if s.projectSession(&v); v.Composer.Continues {
		t.Error("continued a running turn")
	}
}
