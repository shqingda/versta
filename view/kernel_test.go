package view

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shqingda/versta/kernel/rpc"
	"github.com/shqingda/versta/kernel/session"
	"github.com/shqingda/versta/kernel/store"
	"github.com/shqingda/versta/llm"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// record writes the patches of TestSessionThroughTheView for the page's tests.
var record = flag.Bool("record", false, "write web/src/testdata/session.json")

// mirror keeps a copy of the view from patches alone, as the page does.
type mirror struct {
	mu      sync.Mutex
	rev     int64
	singles map[string]json.RawMessage
	colls   map[string]*mirrorColl
	appends int
	gap     bool
	patches []Patch
}

type mirrorColl struct {
	order []string
	byID  map[string]map[string]any
}

func newMirror() *mirror {
	return &mirror{singles: map[string]json.RawMessage{}, colls: map[string]*mirrorColl{}}
}

func (m *mirror) coll(name string) *mirrorColl {
	c := m.colls[name]
	if c == nil {
		c = &mirrorColl{byID: map[string]map[string]any{}}
		m.colls[name] = c
	}
	return c
}

func (m *mirror) apply(p Patch) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p.Rev != m.rev+1 {
		m.gap = true
	}
	m.rev = p.Rev
	m.patches = append(m.patches, p)
	// The page sees the patch as JSON.
	b, _ := json.Marshal(p)
	var raw struct {
		Ops []struct {
			Op    OpKind          `json:"op"`
			Coll  string          `json:"coll"`
			ID    string          `json:"id"`
			Field string          `json:"field"`
			Value json.RawMessage `json:"value"`
		} `json:"ops"`
	}
	json.Unmarshal(b, &raw)
	for _, op := range raw.Ops {
		switch op.Op {
		case OpSet:
			m.singles[op.Coll] = op.Value
		case OpUpsert:
			var v map[string]any
			json.Unmarshal(op.Value, &v)
			c := m.coll(op.Coll)
			if _, ok := c.byID[op.ID]; !ok {
				c.order = append(c.order, op.ID)
			}
			c.byID[op.ID] = v
		case OpRemove:
			c := m.coll(op.Coll)
			delete(c.byID, op.ID)
			for i, id := range c.order {
				if id == op.ID {
					c.order = append(c.order[:i], c.order[i+1:]...)
					break
				}
			}
		case OpAppend:
			var s string
			json.Unmarshal(op.Value, &s)
			it := m.coll(op.Coll).byID[op.ID]
			old, _ := it[op.Field].(string)
			it[op.Field] = old + s
			m.appends++
		case OpOrder:
			var ids []string
			json.Unmarshal(op.Value, &ids)
			m.coll(op.Coll).order = ids
		}
	}
}

// items is the mirror's items as JSON, in order.
func (m *mirror) json(coll string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.coll(coll)
	out := make([]map[string]any, 0, len(c.order))
	for _, id := range c.order {
		out = append(out, c.byID[id])
	}
	b, _ := json.Marshal(out)
	return string(b)
}

func asJSON(v any) string {
	b, _ := json.Marshal(v)
	// Through a map, as the mirror holds it, so that key order matches.
	var x any
	json.Unmarshal(b, &x)
	b, _ = json.Marshal(x)
	return string(b)
}

// harness runs a store against a kernel with a scripted model.
type harness struct {
	t *testing.T
	s *Store
	v *Versta
	m *mirror
}

func start(t *testing.T, dir string, script *llm.Script, opts ...func(*rpc.Server)) *harness {
	t.Helper()
	// Every Mac the tests run on has VS Code and nothing else.
	hasApp = func(app string) bool { return app == "Visual Studio Code" }
	st, err := store.Open(filepath.Join(t.TempDir(), "versta.db"))
	if err != nil {
		t.Fatal(err)
	}
	mgr := session.New(st, func(string) (llm.Provider, error) { return script, nil })
	mgr.Defaults = func() (string, string) { return "script", "script" }
	m := newMirror()
	s := NewStore(dir, nil, m.apply)
	ctx, cancel := context.WithCancel(context.Background())
	cr, cw := io.Pipe()
	fr, fw := io.Pipe()
	srv := &rpc.Server{Sessions: mgr}
	for _, o := range opts {
		o(srv)
	}
	done := make(chan struct{}, 2)
	go func() { srv.Serve(ctx, cr, fw); fw.Close(); done <- struct{}{} }()
	go func() { s.Run(ctx, cw, fr); done <- struct{}{} }()
	t.Cleanup(func() {
		cancel()
		cw.Close()
		cr.Close()
		<-done
		<-done
		mgr.Close()
		st.Close()
	})
	return &harness{t: t, s: s, v: NewService(s), m: m}
}

// until waits for the view to meet cond.
func (h *harness) until(what string, cond func(View) bool) View {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		v := h.v.Snapshot()
		if cond(v) {
			return v
		}
		if time.Now().After(deadline) {
			b, _ := json.MarshalIndent(v, "", "  ")
			h.t.Fatalf("waiting for %s:\n%s", what, b)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func itemByID(v View, id string) *Item {
	for i := range v.Items {
		if v.Items[i].ID == id {
			return &v.Items[i]
		}
	}
	return nil
}

func TestSessionThroughTheView(t *testing.T) {
	// Named as the demo's folder, so the recording needs only its path
	// replaced.
	dir := filepath.Join(t.TempDir(), "calc")
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("todo: ship\n"), 0o644)
	reply := "Marked it done: the note now says it shipped, and nothing else changed."
	script := &llm.Script{Delay: 15 * time.Millisecond, Turns: []llm.Turn{
		{Text: "Let me look.", Calls: []llm.ToolCall{llm.Call("c1", "read_file", map[string]string{"path": "notes.txt"})}},
		{Calls: []llm.ToolCall{llm.Call("c2", "write_file", map[string]string{"path": "notes.txt", "content": "done: ship\n"})}},
		{Text: reply},
	}}
	h := start(t, dir, script)

	v := h.until("a session", func(v View) bool { return v.App.Connection == ConnReady && v.Current != nil })
	id := v.Current.ID
	if v.Current.Cwd != dir || v.Current.State != StateIdle || v.Current.Mode != "ask" {
		t.Fatalf("%+v", v.Current)
	}

	// The prompt does not hold the turn: it returns once the kernel has it.
	began := time.Now()
	if err := h.v.Submit(id, "mark the todo done"); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(began); d > 2*time.Second {
		t.Fatalf("Submit took %s", d)
	}

	v = h.until("the permission request", func(v View) bool { return len(v.Permissions) == 1 })
	p := v.Permissions[0]
	if p.SessionID != id || p.Subject.Type != "tool_call" || p.Subject.ToolCallID != "c2" || p.Title == "" {
		t.Errorf("%+v", p)
	}
	if p.Diff == nil || p.Diff.Path != "notes.txt" || p.Diff.Operation != "add" || p.Diff.Added != 1 {
		t.Errorf("diff %+v", p.Diff)
	}
	var opts []string
	for _, o := range p.Options {
		opts = append(opts, o.OptionID+":"+string(o.Kind))
	}
	if got := strings.Join(opts, " "); !strings.HasPrefix(got, "allow:allow_once") || !strings.HasSuffix(got, "reject:reject_once") {
		t.Errorf("options %s", got)
	}
	if v.Current.State != StateRequiresAction {
		t.Errorf("state %s", v.Current.State)
	}
	if v.Current.Since < began.Add(-time.Second).UnixMilli() {
		t.Errorf("the running turn began at %d", v.Current.Since)
	}
	if itemByID(v, "t:c2") != nil {
		t.Error("the step waiting on the request shows as a row too")
	}
	if it := itemByID(v, "t:c1"); it == nil || it.Tool.Status != ToolCompleted || it.Tool.Kind != KindRead || it.Tool.Target != "notes.txt" {
		t.Errorf("read row %+v", it)
	}
	if rows := v.Sessions; len(rows) == 0 || rows[0].ID != id || rows[0].Group != GroupWaiting {
		t.Errorf("sidebar %+v", rows)
	}

	if err := h.v.RespondPermission(p.ID, "nope", "", ""); err == nil {
		t.Error("an unknown option was taken")
	}
	if err := h.v.RespondPermission(p.ID, optAllow, "", ""); err != nil {
		t.Fatal(err)
	}

	v = h.until("the turn's end", func(v View) bool {
		return v.Current.State == StateIdle && len(v.Permissions) == 0 && slicesHas(v.Items, func(it Item) bool { return it.Kind == ItemAgentMessage && it.Text == reply && !it.Streaming })
	})
	if v.Current.Since != 0 {
		t.Errorf("an idle session counts from %d", v.Current.Since)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "notes.txt")); string(b) != "done: ship\n" {
		t.Errorf("%q", b)
	}
	// The finished turn folds its steps under one line.
	var fold *Item
	for i := range v.Items {
		if v.Items[i].Kind == ItemFold && strings.HasPrefix(v.Items[i].ID, "work:") {
			fold = &v.Items[i]
		}
	}
	if fold == nil {
		t.Fatalf("no work fold in %+v", v.Items)
	}
	w := itemByID(v, "t:c2")
	if w == nil || w.Parent != fold.ID || w.Tool.Status != ToolCompleted || len(w.Tool.Content) != 1 || w.Tool.Content[0].Diff == nil {
		t.Errorf("write row %+v", w)
	}
	if last := v.Items[len(v.Items)-1]; last.Kind != ItemAgentMessage && last.Kind != ItemTurnActions && last.Kind != ItemTurnSummary {
		t.Errorf("last item %+v", last)
	}

	// The page's copy, built from patches alone, is the view.
	v = h.v.Snapshot()
	if *record {
		// The page's store test replays this stream (web/src/store.test.ts).
		h.m.mu.Lock()
		b, _ := json.MarshalIndent(map[string]any{"patches": h.m.patches, "view": v}, "", " ")
		h.m.mu.Unlock()
		b = bytes.ReplaceAll(b, []byte(dir), []byte("/work/calc"))
		if err := os.WriteFile("../web/src/testdata/session.json", append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if h.m.gap {
		t.Error("the revisions have a gap")
	}
	if h.m.appends == 0 {
		t.Error("streamed text came whole, not appended")
	}
	if got, want := h.m.json(CollItems), asJSON(v.Items); got != want {
		t.Errorf("items from patches\n got %s\nwant %s", got, want)
	}
	if got, want := h.m.json(CollSessions), asJSON(v.Sessions); got != want {
		t.Errorf("sessions from patches\n got %s\nwant %s", got, want)
	}
	if got, want := string(h.m.singles[CollCurrent]), asJSON(v.Current); asJSON(json.RawMessage(got)) != want {
		t.Errorf("current from patches\n got %s\nwant %s", got, want)
	}
}

// The inspector lists what the session's turns changed, with diffs, and
// takes a file's change back.
func TestInspector(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("todo: ship\n"), 0o644)
	script := &llm.Script{Turns: []llm.Turn{
		{Calls: []llm.ToolCall{llm.Call("c1", "write_file", map[string]string{"path": "notes.txt", "content": "done: ship\n"})}},
		{Text: "Done."},
	}}
	h := start(t, dir, script)
	v := h.until("a session", func(v View) bool { return v.App.Connection == ConnReady && v.Current != nil })
	id := v.Current.ID
	mode := "full"
	if err := h.v.SetMode(mode); err != nil {
		t.Fatal(err)
	}
	h.until("full access", func(v View) bool { return v.Current.Mode == mode })
	if err := h.v.Submit(id, "mark it done"); err != nil {
		t.Fatal(err)
	}
	h.until("the turn's end", func(v View) bool {
		return v.Current.State == StateIdle && slicesHas(v.Items, func(it Item) bool { return it.Text == "Done." })
	})
	if err := h.v.ShowInspector(true, ScopeSession); err != nil {
		t.Fatal(err)
	}
	v = h.until("the changed file with its diff", func(v View) bool {
		return v.Inspector != nil && len(v.Changes) == 1 && v.Changes[0].Diff != nil
	})
	writeView(t, "inspector", v)
	// The turn ends with its reply, the row under it, and what it changed.
	n := len(v.Items)
	acts, sum := v.Items[n-2], v.Items[n-1]
	if acts.Kind != ItemTurnActions || acts.Text != "Done." || acts.TurnSeq == 0 {
		t.Errorf("acts %+v", acts)
	}
	if sum.Kind != ItemTurnSummary || sum.Summary.Paths != "notes.txt" || sum.Summary.Files != 1 {
		t.Errorf("summary %+v", sum.Summary)
	}
	if md := h.v.SessionMarkdown(); !strings.Contains(md, "## User\n\nmark it done") || !strings.Contains(md, "## Assistant\n\nDone.") {
		t.Errorf("markdown %q", md)
	}
	var names []string
	h.v.s.call(func() {
		for _, c := range h.v.s.commands() {
			names = append(names, c.Name)
		}
	})
	if strings.Join(names[:4], " ") != "review init compact fork" {
		t.Errorf("the / menu begins %v", names)
	}
	f := v.Changes[0]
	if f.Path != "notes.txt" || f.Added != 1 || f.Removed != 1 || f.Diff.Added != 1 || v.Inspector.Files != 1 || !v.Inspector.CanRevert {
		t.Fatalf("%+v %+v", f, v.Inspector)
	}
	if err := h.v.RevertFile(f.TurnSeq, f.Abs, false); err != nil {
		t.Fatal(err)
	}
	h.until("the file taken back", func(v View) bool { return len(v.Changes) == 1 && v.Changes[0].Reverted })
	if b, _ := os.ReadFile(filepath.Join(dir, "notes.txt")); string(b) != "todo: ship\n" {
		t.Errorf("%q", b)
	}
	if err := h.v.ShowInspector(false, ""); err != nil {
		t.Fatal(err)
	}
	h.until("the inspector shut", func(v View) bool { return v.Inspector == nil && len(v.Changes) == 0 })

	// ⌘K finds the session by its title and runs commands.
	if err := h.v.ShowPalette(true); err != nil {
		t.Fatal(err)
	}
	writeView(t, "palette", h.until("the palette", func(v View) bool { return v.Palette != nil && len(v.Palette.Rows) > 0 }))
	if err := h.v.SearchPalette("MARK"); err != nil {
		t.Fatal(err)
	}
	v = h.until("the palette's match", func(v View) bool {
		return v.Palette != nil && len(v.Palette.Rows) > 0 && v.Palette.Rows[0].ID == "s:"+id
	})
	for _, r := range v.Palette.Rows {
		if strings.HasPrefix(r.ID, "c:") {
			t.Errorf("a command matched %q: %+v", "MARK", r)
		}
	}
	if err := h.v.RunPalette("c:inspector"); err != nil {
		t.Fatal(err)
	}
	h.until("the inspector open, the palette shut", func(v View) bool { return v.Inspector != nil && v.Palette == nil })
}

// The scheduled tasks page makes, lists, turns off and deletes a task.
func TestAutomations(t *testing.T) {
	h := start(t, t.TempDir(), &llm.Script{})
	h.until("ready", func(v View) bool { return v.App.Connection == ConnReady })
	if err := h.v.ShowAutomations(true); err != nil {
		t.Fatal(err)
	}
	h.until("the page", func(v View) bool { return v.AutoPage != nil && !v.AutoPage.Loading && v.App.Page == PageAutomations })
	f := h.v.AutomationForm("")
	if f.Trigger.Repeat != "daily" || f.Mode != "auto" || !f.Enabled {
		t.Fatalf("%+v", f)
	}
	if next, err := h.v.NextRun(f.Trigger); err != nil || next == "" {
		t.Fatalf("%q %v", next, err)
	}
	if err := h.v.SaveAutomation(f); err == nil {
		t.Fatal("saved a task with no name")
	}
	f.Name, f.Prompt = "每日巡检", "check the deps"
	f.Trigger = Trigger{Repeat: "weekly", At: "17:00", Weekday: 5}
	if err := h.v.SaveAutomation(f); err != nil {
		t.Fatal(err)
	}
	v := h.until("the row", func(v View) bool { return len(v.Automations) == 1 })
	r := v.Automations[0]
	if r.Time != "17:00" || r.Name != "每日巡检" || !r.Enabled || r.Last == "" || r.Meta == "" {
		t.Fatalf("%+v", r)
	}
	writeView(t, "automations", h.v.Snapshot())
	if got := h.v.AutomationForm(r.ID); got.Trigger != f.Trigger || got.Prompt != f.Prompt {
		t.Errorf("%+v", got)
	}
	if err := h.v.EnableAutomation(r.ID, false); err != nil {
		t.Fatal(err)
	}
	h.until("turned off", func(v View) bool { return len(v.Automations) == 1 && !v.Automations[0].Enabled })
	if err := h.v.DeleteAutomation(r.ID); err != nil {
		t.Fatal(err)
	}
	h.until("deleted", func(v View) bool { return len(v.Automations) == 0 })
	if err := h.v.ShowAutomations(false); err != nil {
		t.Fatal(err)
	}
	h.until("back to the session", func(v View) bool { return v.AutoPage == nil && v.App.Page == PageSession })
}

// The settings window reads the settings and changes them.
func TestSettings(t *testing.T) {
	h := start(t, t.TempDir(), &llm.Script{})
	h.until("ready", func(v View) bool { return v.App.Connection == ConnReady })
	if err := h.v.OpenSettings(); err != nil {
		t.Fatal(err)
	}
	v := h.until("the settings", func(v View) bool { return v.Settings != nil })
	if !v.Settings.NotifyDone || v.Settings.ReduceMotion || len(v.Settings.Efforts) != 3 || v.Settings.Efforts[0].Name != "低" {
		t.Fatalf("%+v", v.Settings)
	}
	off, on, full, size, violet, tinted, newline := false, true, "full", "large", "violet", "tinted", "newline"
	if err := h.v.UpdateSettings(SettingsPatch{NotifyDone: &off, ReduceMotion: &on, Mode: &full, TextSize: &size,
		Accent: &violet, Glass: &tinted, ReduceTransparency: &on, ReturnKey: &newline}); err != nil {
		t.Fatal(err)
	}
	v = h.until("saved", func(v View) bool { return v.Settings != nil && !v.Settings.NotifyDone && v.Settings.ReduceMotion })
	if v.Settings.Mode != "full" || !v.App.ReduceMotion || v.App.TextSize != "large" || !v.Settings.NotifyWait {
		t.Fatalf("%+v %+v", v.Settings, v.App)
	}
	if v.App.Accent != "violet" || v.App.Glass != "tinted" || !v.App.ReduceTransparency || len(v.Settings.Accents) != 6 ||
		v.App.ReturnKey != "newline" || v.Settings.ReturnKey != "newline" || len(v.Settings.ReturnKeys) != 2 {
		t.Fatalf("look %+v", v.App)
	}
	// A color the settings don't offer is left alone.
	pink := "pink"
	bad := "tab"
	if err := h.v.UpdateSettings(SettingsPatch{Accent: &pink, NotifyDone: &on, ReturnKey: &bad}); err != nil {
		t.Fatal(err)
	}
	v = h.until("saved again", func(v View) bool { return v.Settings != nil && v.Settings.NotifyDone })
	if v.Settings.Accent != "violet" || v.Settings.ReturnKey != "newline" {
		t.Errorf("accent %q return %q", v.Settings.Accent, v.Settings.ReturnKey)
	}
	writeView(t, "settings-look", h.v.Snapshot())

	// The shortcuts and the browser's downloads.
	if len(v.Settings.Shortcuts) != 3 || v.Settings.Shortcuts[0].Items[0].Keys != "⌘N" || filepath.Base(v.Settings.Downloads) != "Downloads" || v.Settings.CanClear {
		t.Fatalf("shortcuts %+v downloads %q clear %v", v.Settings.Shortcuts, v.Settings.Downloads, v.Settings.CanClear)
	}
	dl := t.TempDir()
	os.WriteFile(filepath.Join(dl, "a.zip"), nil, 0o644)
	if err := h.v.s.act(func() ([]proto.Command, error) { return h.v.s.saveBrowsing(&dl, false) }); err != nil {
		t.Fatal(err)
	}
	h.until("the downloads folder", func(v View) bool { return v.Settings.Downloads == dl })
	if p := h.v.DownloadPath("../a.zip"); p != filepath.Join(dl, "a 2.zip") {
		t.Errorf("download path %q", p)
	}
	if err := h.v.ClearBrowsing(); err == nil {
		t.Error("cleared a browser the app has not")
	}
	none := ""
	if err := h.v.UpdateSettings(SettingsPatch{Accent: &none, Glass: &none, ReduceTransparency: &off}); err != nil {
		t.Fatal(err)
	}
	v = h.until("the look reset", func(v View) bool { return v.App.Accent == "" && !v.App.ReduceTransparency })
	writeView(t, "settings", h.v.Snapshot())
}

// writeView keeps, with -record, a view for the page's dev preview
// (?view=name).
func writeView(t *testing.T, name string, v View) {
	if !*record {
		return
	}
	b, _ := json.MarshalIndent(v, "", " ")
	// The test's folder reads as the demo's.
	b = regexp.MustCompile(`(/private)?/var/folders/[^"]*/001`).ReplaceAll(b, []byte("/work/calc"))
	b = regexp.MustCompile(`\b001\b`).ReplaceAll(b, []byte("calc"))
	// Other folders, and this machine's home, read as anyone's.
	b = regexp.MustCompile(`(/private)?/var/folders/[^"]*`).ReplaceAll(b, []byte("/Users/you/Downloads"))
	if home, err := os.UserHomeDir(); err == nil {
		b = bytes.ReplaceAll(b, []byte(home), []byte("/Users/you"))
	}
	if err := os.WriteFile("../web/src/testdata/"+name+".json", append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A session with nothing in it offers ways to begin, from how its folder
// stands, and begins with one.
func TestFreshSession(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module calc\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "calc.go"), []byte("package calc\n"), 0o644)
	git("init", "-q", "-b", "main")
	git("add", ".")
	git("commit", "-q", "-m", "init")
	os.WriteFile(filepath.Join(dir, "calc.go"), []byte("package calc\n\nfunc Add(a, b int) int { return a + b }\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "calc_test.go"), []byte("package calc\n"), 0o644)

	h := start(t, dir, &llm.Script{Turns: []llm.Turn{{Text: "Written."}}})
	v := h.until("the starts", func(v View) bool {
		return v.Current != nil && v.Current.Start != nil && v.Current.Start.Sub != "" && len(v.Current.Start.Starts) == 3
	})
	if st := v.Current.Start; st.Starts[0].ID != "tests" || st.Starts[1].ID != "review" || st.Starts[2].ID != "agents" {
		t.Fatalf("%+v", st)
	}
	if c := v.Composer; !c.Fresh || c.Branch != "main" || !c.CanWorktree || c.Project == "" {
		t.Fatalf("%+v", c)
	}
	if r := v.Sessions[0]; r.Ago != "" {
		t.Errorf("a new session's row says %q", r.Ago)
	}
	writeView(t, "new", v)
	if err := h.v.StartWith("agents"); err != nil {
		t.Fatal(err)
	}
	h.until("the prompt sent", func(v View) bool {
		return v.Current.Start == nil && !v.Composer.Fresh && slicesHas(v.Items, func(it Item) bool { return it.Kind == ItemUserMessage })
	})
}

func TestQuestionAndSubmitRouting(t *testing.T) {
	dir := t.TempDir()
	script := &llm.Script{Turns: []llm.Turn{
		{Calls: []llm.ToolCall{llm.Call("q1", "ask_user", map[string]any{"question": "Which?", "options": []string{"Red", "Blue"}})}},
		{Text: "Blue it is."},
	}}
	h := start(t, dir, script)
	v := h.until("a session", func(v View) bool { return v.App.Connection == ConnReady && v.Current != nil })
	id := v.Current.ID
	if err := h.v.Submit(id, "pick a color"); err != nil {
		t.Fatal(err)
	}
	v = h.until("the question", func(v View) bool { return len(v.Permissions) == 1 })
	writeView(t, "question", v)
	q := v.Permissions[0]
	if q.Question != "Which?" || len(q.Options) != 2 || q.Options[1].Name != "Blue" {
		t.Fatalf("%+v", q)
	}
	if v.Composer.Placeholder == "" || v.Composer.Placeholder == locales.ComposerPlaceholder() {
		t.Errorf("placeholder %q", v.Composer.Placeholder)
	}
	if err := h.v.AnswerQuestion(q.ID, "1", ""); err != nil {
		t.Fatal(err)
	}
	h.until("the answer", func(v View) bool {
		return v.Current.State == StateIdle && len(v.Permissions) == 0 && slicesHas(v.Items, func(it Item) bool { return it.Text == "Blue it is." })
	})
	if got := script.Requests[len(script.Requests)-1]; !bytes.Contains(must(json.Marshal(got.Messages)), []byte("Blue")) {
		t.Error("the answer did not reach the model")
	}
}

func must(b []byte, _ error) []byte { return b }

func slicesHas(items []Item, f func(Item) bool) bool {
	for _, it := range items {
		if f(it) {
			return true
		}
	}
	return false
}

// An account is added from the settings: a sign-in shows what the user has
// to do and can be given up; a key adds the account at once.
func TestAddAccount(t *testing.T) {
	h := start(t, t.TempDir(), &llm.Script{}, func(srv *rpc.Server) {
		srv.Login = func(ctx context.Context, q proto.Login, progress func(proto.LoginProgress)) (proto.Account, error) {
			if q.Key != "" {
				return proto.Account{ID: q.Provider, Name: "Anthropic", Provider: q.Provider}, nil
			}
			progress(proto.LoginProgress{URL: "https://auth.example.test/sign-in"})
			<-ctx.Done()
			return proto.Account{}, ctx.Err()
		}
	})
	h.until("ready", func(v View) bool { return v.App.Connection == ConnReady })
	if err := h.v.OpenSettings(); err != nil {
		t.Fatal(err)
	}
	v := h.until("the settings", func(v View) bool { return v.Settings != nil })
	var openai, anthropic *ProviderRow
	for i, p := range v.Settings.Providers {
		switch p.ID {
		case "openai":
			openai = &v.Settings.Providers[i]
		case "anthropic":
			anthropic = &v.Settings.Providers[i]
		}
	}
	if openai == nil || len(openai.Logins) != 1 || openai.Logins[0].ID != "chatgpt" || !openai.Key || anthropic == nil || len(anthropic.Logins) != 0 || !anthropic.Key {
		t.Fatalf("providers %+v", v.Settings.Providers)
	}
	if v.Settings.Providers[0].Logins == nil || len(v.Settings.Providers[0].Logins) == 0 {
		t.Errorf("sign-ins come first: %+v", v.Settings.Providers[0])
	}

	if err := h.v.Login("openai", "chatgpt", "", false); err != nil {
		t.Fatal(err)
	}
	v = h.until("the page to open", func(v View) bool { return v.Settings.SignIn != nil && v.Settings.SignIn.URL != "" })
	if in := v.Settings.SignIn; in.Provider != "openai" || in.Name != "OpenAI" || in.URL != "https://auth.example.test/sign-in" {
		t.Errorf("sign-in %+v", in)
	}
	writeView(t, "signin", v)
	if err := h.v.CancelLogin(); err != nil {
		t.Fatal(err)
	}
	h.until("the sign-in given up", func(v View) bool { return v.Settings.SignIn == nil })

	if err := h.v.Login("anthropic", "", "  sk-test  ", false); err != nil {
		t.Fatal(err)
	}
	v = h.until("the account", func(v View) bool { return len(v.Settings.Accounts) == 1 })
	if a := v.Settings.Accounts[0]; a.ID != "anthropic" || a.Name != "Anthropic" {
		t.Errorf("account %+v", a)
	}
}

// The Extensions tabs: agents, hooks, MCP servers and plugins, kept in the
// project so the test writes nothing of the user's.
func TestExtensions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	h := start(t, dir, &llm.Script{}, func(srv *rpc.Server) {
		srv.Sessions.UseMCP(filepath.Join(t.TempDir(), "mcp.json"))
	})
	h.until("ready", func(v View) bool { return v.App.Connection == ConnReady })
	if err := h.v.OpenSettings(); err != nil {
		t.Fatal(err)
	}
	v := h.until("the agents", func(v View) bool { return v.Settings != nil && len(v.Settings.Agents) > 0 })
	if v.Settings.Agents[0].Scope != "内置" || len(v.Settings.HookEvents) != 3 {
		t.Errorf("agents %+v events %+v", v.Settings.Agents, v.Settings.HookEvents)
	}

	// A hook is added, changed, then removed.
	if err := h.v.SaveHook("", "Stop", "", "  ", true); err == nil {
		t.Error("saved a hook with no command")
	}
	if err := h.v.SaveHook("", "PreToolUse", "shell", "echo hi", true); err != nil {
		t.Fatal(err)
	}
	v = h.until("the hook", func(v View) bool { return len(v.Settings.Hooks) == 1 })
	hk := v.Settings.Hooks[0]
	if hk.ID != "p0" || !hk.Editable || hk.Matcher != "shell" || hk.Scope != "项目" {
		t.Fatalf("hook %+v", hk)
	}
	if err := h.v.SaveHook(hk.ID, "Stop", "", "echo bye", true); err != nil {
		t.Fatal(err)
	}
	h.until("the changed hook", func(v View) bool {
		return len(v.Settings.Hooks) == 1 && v.Settings.Hooks[0].Event == "Stop" && v.Settings.Hooks[0].Command == "echo bye"
	})
	if err := h.v.SaveHook(hk.ID, "Stop", "", "", true); err != nil {
		t.Fatal(err)
	}
	h.until("no hooks", func(v View) bool { return len(v.Settings.Hooks) == 0 })

	// An MCP server from a command line; the project's waits to be trusted.
	if err := h.v.AddMCP("echo", "", true); err == nil {
		t.Error("added a server with no command")
	}
	if err := h.v.AddMCP("echo", "cat -u", true); err != nil {
		t.Fatal(err)
	}
	v = h.until("the server", func(v View) bool { return len(v.Settings.MCP) == 1 })
	if m := v.Settings.MCP[0]; m.Target != "cat -u" || !m.Project {
		t.Errorf("server %+v", m)
	}

	// A server that fails to start can be tried again.
	if err := h.v.AddMCP("broken", "/no/such/server", false); err != nil {
		t.Fatal(err)
	}
	failed := func(v View) bool {
		return slices.ContainsFunc(v.Settings.MCP, func(m MCPRow) bool { return m.Name == "broken" && m.Failed })
	}
	h.until("the broken server", failed)
	if err := h.v.RetryMCP("broken"); err != nil {
		t.Fatal(err)
	}
	h.until("failing again", failed)

	// A plugin from a folder: installed, turned off, removed.
	src := filepath.Join(t.TempDir(), "tidy")
	os.MkdirAll(filepath.Join(src, ".versta-plugin"), 0o755)
	os.WriteFile(filepath.Join(src, ".versta-plugin", "plugin.json"), []byte(`{"name":"tidy","version":"1.0.0","description":"Keeps things tidy"}`), 0o644)
	if err := h.v.InstallPlugin(src, true); err != nil {
		t.Fatal(err)
	}
	v = h.until("the plugin", func(v View) bool { return len(v.Settings.Plugins) == 1 })
	if p := v.Settings.Plugins[0]; p.Name != "tidy" || p.Version != "1.0.0" || !p.Enabled {
		t.Fatalf("plugin %+v", p)
	}
	writeView(t, "extensions", h.v.Snapshot())
	if err := h.v.TogglePlugin("tidy", false); err != nil {
		t.Fatal(err)
	}
	h.until("the plugin off", func(v View) bool { return len(v.Settings.Plugins) == 1 && !v.Settings.Plugins[0].Enabled })
	if err := h.v.RemovePlugin("tidy"); err != nil {
		t.Fatal(err)
	}
	h.until("no plugins", func(v View) bool { return len(v.Settings.Plugins) == 0 })
}

// The inspector's files, terminal and browser tabs.
func TestInspectorTabs(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "src"), 0o755)
	os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	os.WriteFile(filepath.Join(dir, "src", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Calc\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "logo.png"), []byte("\x89PNG\x00\x00"), 0o644)
	h := start(t, dir, &llm.Script{})
	v := h.until("a session", func(v View) bool { return v.App.Connection == ConnReady && v.Current != nil })
	id := v.Current.ID

	// Files: folders first, .git left out; a folder opens, a file shows.
	if err := h.v.ShowInspectorTab(TabFiles); err != nil {
		t.Fatal(err)
	}
	v = h.until("the tree", func(v View) bool { return v.Inspector != nil && v.Inspector.Tree != nil })
	if names := rowNames(v.Inspector.Tree.Rows); names != "src/ logo.png README.md" || len(v.Inspector.Tabs) != 4 {
		t.Fatalf("tree %q tabs %+v", names, v.Inspector.Tabs)
	}
	if err := h.v.OpenTreeFolder("src", true); err != nil {
		t.Fatal(err)
	}
	if err := h.v.PickFile("src/main.go"); err != nil {
		t.Fatal(err)
	}
	v = h.until("the file", func(v View) bool { return v.Inspector.Tree.File != nil })
	if names := rowNames(v.Inspector.Tree.Rows); names != "src/ main.go logo.png README.md" {
		t.Errorf("tree %q", names)
	}
	if f := v.Inspector.Tree.File; len(f.Lines) != 3 || f.Lines[2] != "func main() {}" || f.Note != "" {
		t.Errorf("file %+v", f)
	}
	writeView(t, "inspector-files", v)
	if err := h.v.PickFile("logo.png"); err != nil {
		t.Fatal(err)
	}
	h.until("a binary file", func(v View) bool {
		f := v.Inspector.Tree.File
		return f.Path == "logo.png" && len(f.Lines) == 0 && f.Note != ""
	})
	for _, bad := range []string{"../x", "/etc/passwd", ".."} {
		if h.v.PickFile(bad) == nil || h.v.OpenTreeFolder(bad, true) == nil {
			t.Errorf("reached %q", bad)
		}
	}

	// Terminal: the user's command and what it printed.
	if err := h.v.ShowInspectorTab(TabTerminal); err != nil {
		t.Fatal(err)
	}
	h.until("the terminal", func(v View) bool { return v.Inspector.Terminal != nil && v.Inspector.Terminal.CanRun })
	if err := h.v.RunShell(id, "echo hello"); err != nil {
		t.Fatal(err)
	}
	v = h.until("the run", func(v View) bool {
		r := v.Inspector.Terminal.Runs
		return len(r) == 1 && !r[0].Running && strings.Contains(r[0].Output, "hello")
	})
	if r := v.Inspector.Terminal.Runs[0]; !r.Mine || r.Command != "echo hello" {
		t.Errorf("run %+v", r)
	}
	writeView(t, "inspector-terminal", v)

	// Browser: an address gets its scheme; tabs open, switch and close.
	if err := h.v.ShowInspectorTab(TabBrowser); err != nil {
		t.Fatal(err)
	}
	h.until("the browser", func(v View) bool { return v.Inspector.Browser != nil })
	if err := h.v.Browse("go", 0, "localhost:5173/app"); err != nil {
		t.Fatal(err)
	}
	h.until("the page", func(v View) bool { return v.Inspector.Browser.URL == "http://localhost:5173/app" })
	if err := h.v.Browse("new", 0, "example.com"); err != nil {
		t.Fatal(err)
	}
	v = h.until("two tabs", func(v View) bool { return len(v.Inspector.Browser.Tabs) == 2 })
	if b := v.Inspector.Browser; b.Tab != 1 || b.URL != "https://example.com" || b.Tabs[0].Title != "localhost:5173/app" {
		t.Errorf("browser %+v", b)
	}
	writeView(t, "inspector-browser", v)
	if err := h.v.Browse("close", 1, ""); err != nil {
		t.Fatal(err)
	}
	h.until("one tab", func(v View) bool { b := v.Inspector.Browser; return len(b.Tabs) == 1 && b.Tab == 0 })
	if h.v.Browse("go", 0, "javascript:alert(1)") == nil || h.v.Browse("select", 5, "") == nil {
		t.Error("took a bad address or tab")
	}
}

func rowNames(rows []FileRow) string {
	var out []string
	for _, r := range rows {
		n := r.Name
		if r.Dir {
			n += "/"
		}
		out = append(out, n)
	}
	return strings.Join(out, " ")
}

// ⌘K switches to the models, and opens the terminal.
func TestPaletteModelAndTerminal(t *testing.T) {
	h := start(t, t.TempDir(), &llm.Script{})
	h.until("a session", func(v View) bool { return v.App.Connection == ConnReady && v.Current != nil })
	if err := h.v.ShowPalette(true); err != nil {
		t.Fatal(err)
	}
	v := h.until("the palette", func(v View) bool { return v.Palette != nil })
	if !slices.ContainsFunc(v.Palette.Rows, func(r PaletteRow) bool { return r.ID == "c:model" }) || !slices.ContainsFunc(v.Palette.Rows, func(r PaletteRow) bool { return r.ID == "c:terminal" }) {
		t.Fatalf("rows %+v", v.Palette.Rows)
	}
	if err := h.v.RunPalette("c:model"); err != nil {
		t.Fatal(err)
	}
	v = h.until("the models", func(v View) bool { return v.Palette != nil && v.Palette.Mode == "models" })
	for _, r := range v.Palette.Rows {
		if !strings.HasPrefix(r.ID, "m:") {
			t.Errorf("row %+v", r)
		}
	}
	// One "切换权限模式…" lists the three modes, the session's checked.
	if err := h.v.RunPalette("c:mode"); err != nil {
		t.Fatal(err)
	}
	v = h.until("the modes", func(v View) bool { return v.Palette != nil && v.Palette.Mode == "modes" })
	if r := v.Palette.Rows; len(r) != 3 || r[0].ID != "p:ask" || r[0].Right != "✓" || r[2].Detail == "" {
		t.Fatalf("modes %+v", r)
	}
	if err := h.v.RunPalette("p:full"); err != nil {
		t.Fatal(err)
	}
	h.until("full access", func(v View) bool { return v.Palette == nil && v.Current.Mode == "full" })
	if err := h.v.ShowPalette(true); err != nil {
		t.Fatal(err)
	}
	if err := h.v.RunPalette("c:terminal"); err != nil {
		t.Fatal(err)
	}
	h.until("the terminal", func(v View) bool {
		return v.Palette == nil && v.Inspector != nil && v.Inspector.Tab == TabTerminal
	})
}

// With no project, the composer waits for one; a folder dropped on the
// window starts a session in it, a file does nothing.
func TestDropFolder(t *testing.T) {
	h := start(t, "", &llm.Script{})
	v := h.until("ready", func(v View) bool { return v.App.Connection == ConnReady })
	if v.Current != nil || v.Composer.CanSend || v.Composer.Placeholder != "选好项目后，在这里描述任务" {
		t.Fatalf("composer %+v", v.Composer)
	}
	writeView(t, "empty", v)
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	os.WriteFile(file, nil, 0o644)
	if ok, err := h.v.DropFolder([]string{file}); ok || err != nil {
		t.Fatalf("dropped a file: %v %v", ok, err)
	}
	if ok, err := h.v.DropFolder([]string{file, dir}); !ok || err != nil {
		t.Fatalf("drop: %v %v", ok, err)
	}
	h.until("the session", func(v View) bool { return v.Current != nil && v.Current.Cwd == dir })
	if ok, _ := h.v.DropFolder([]string{dir}); ok {
		t.Error("dropped on a project")
	}
}

// In a git folder the inspector opens on what is not committed, with a
// drafted commit message; files go back to the commit one by one or all.
func TestUncommitted(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644)
	git("add", "-A")
	git("commit", "-q", "-m", "init")
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("new\n"), 0o644)

	h := start(t, dir, &llm.Script{Turns: []llm.Turn{{Text: "Count to two"}}})
	h.until("the branch", func(v View) bool { return v.Current != nil && strings.Contains(v.Current.Subtitle, "main") })
	if err := h.v.ShowInspector(true, ""); err != nil {
		t.Fatal(err)
	}
	v := h.until("the files and a message", func(v View) bool {
		return v.Inspector != nil && len(v.Changes) == 2 && v.Inspector.Message != ""
	})
	if i := v.Inspector; i.Scope != ScopeUncommitted || i.Message != "Count to two" || !i.CanDiscard {
		t.Fatalf("inspector %+v", i)
	}
	writeView(t, "inspector-commit", v)

	// The new file goes; then the changed one is as committed.
	if err := h.v.Discard(filepath.Join(dir, "b.txt")); err != nil {
		t.Fatal(err)
	}
	h.until("one file", func(v View) bool { return len(v.Changes) == 1 })
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); !os.IsNotExist(err) {
		t.Errorf("b.txt is still there: %v", err)
	}
	if err := h.v.Discard(""); err != nil {
		t.Fatal(err)
	}
	h.until("no files", func(v View) bool { return v.Inspector != nil && len(v.Changes) == 0 && !v.Inspector.Loading })
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "one\n" {
		t.Errorf("a.txt is %q", b)
	}
	if err := h.v.Discard("/etc/hosts"); err != nil {
		t.Fatal(err)
	}
	h.until("refused", func(v View) bool {
		return slicesHas(v.Items, func(it Item) bool { return strings.Contains(it.Text, "outside the folder") })
	})
}
