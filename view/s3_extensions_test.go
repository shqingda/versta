package view

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/skills"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestS3MemorySkills(t *testing.T) {
	v, dir := s3Service(t)
	var loader skills.Loader
	for _, scope := range []string{"global", "project"} {
		if err := v.WriteMemory(scope, scope+" fixture"); err != nil {
			t.Fatal(err)
		}
		if got, err := v.ReadMemory(scope); err != nil || got != scope+" fixture" {
			t.Fatal(got, err)
		}
	}
	if err := v.WriteMemory("typo", "overwrite"); err == nil {
		t.Fatal("unknown scope accepted")
	}
	if err := v.CreateSkill(true, "sample", "---\nname: sample\ndescription: fixture\n---\nbody"); err != nil {
		t.Fatal(err)
	}
	catalog := loader.Load(dir)
	if _, ok := catalog.Find("sample"); !ok || !strings.Contains(catalog.Prompt, "global fixture") || !strings.Contains(catalog.Prompt, "project fixture") {
		t.Fatal("missing skill or memory")
	}
	if err := v.RemoveSkill(true, "sample"); err != nil {
		t.Fatal(err)
	}
	if err := v.WriteMemory("project", ""); err != nil {
		t.Fatal(err)
	}
	catalog = loader.Load(dir)
	if _, ok := catalog.Find("sample"); ok || strings.Contains(catalog.Prompt, "project fixture") || !strings.Contains(catalog.Prompt, "global fixture") {
		t.Fatal("stale catalog")
	}
	if err := v.SaveFormatters([]proto.FormatterInfo{{Command: []string{"gofmt"}, Extensions: []string{".go"}}}); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, ".versta", "formatters.json")); err != nil || !bytes.Contains(b, []byte("gofmt")) {
		t.Fatal(err)
	}
	outside := t.TempDir()
	s3Write(t, filepath.Join(outside, "MEMORY.md"), "private")
	if err := os.Rename(filepath.Join(dir, ".versta"), filepath.Join(dir, "saved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, ".versta")); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ReadMemory("project"); err == nil {
		t.Fatal("followed linked directory")
	}
	for _, err := range []error{v.CreateSkill(true, "sample", "body"), v.RemoveSkill(true, "sample"), v.SaveFormatters(nil), v.WriteMemory("project", "overwrite")} {
		if err == nil {
			t.Fatal("accepted linked config directory")
		}
	}
	if b, err := os.ReadFile(filepath.Join(outside, "MEMORY.md")); err != nil || string(b) != "private" {
		t.Fatal("modified external memory")
	}
}

func TestS3ExtensionsAndSchedules(t *testing.T) {
	v, dir := s3Service(t)
	db, err := store.Open(filepath.Join(t.TempDir(), "fixture.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	h := &host.Host{Store: db}
	h.UseSkills(t.TempDir())
	h.UseMCP(filepath.Join(t.TempDir(), "mcp.json"))
	defer h.MCP.Close()
	send := func(err error, method string) any {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		select {
		case batch := <-v.s.out:
			if len(batch) != 1 || batch[0].Method != method {
				t.Fatalf("expected %s got %+v", method, batch)
			}
			res, err := h.Handle(t.Context(), batch[0])
			if err != nil {
				t.Fatal(err)
			}
			return res
		default:
			t.Fatal("missing command", method)
		}
		return nil
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s3Write(t, filepath.Join(bin, "gopls"), "#!/bin/sh\nexit 1\n")
	s3Write(t, filepath.Join(bin, "go"), "#!/bin/sh\ntest \"$GOPROXY\" = off && test \"$1\" = vet && echo checked\n")
	s3Write(t, filepath.Join(dir, "go.mod"), "module test")
	if !slices.ContainsFunc(v.DiscoverLSP(), func(l host.LSPServer) bool { return l.Path == filepath.Join(bin, "gopls") }) {
		t.Fatal("LSP discovery")
	}
	if d := v.RunDiagnostics(t.Context()); !d.Success || d.Output != "checked" {
		t.Fatal(d)
	}
	list := send(v.AddMCP("sample", "/usr/bin/false", true), proto.MethodMCPSave).(proto.MCPList)
	if len(list.Servers) != 1 || list.Servers[0].Name != "sample" || list.Servers[0].State != "idle" {
		t.Fatal(list)
	}
	send(v.RetryMCP("sample"), proto.MethodMCPRetry)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		list, err = h.MCPList(t.Context(), proto.MCPQuery{Cwd: dir})
		if err != nil {
			t.Fatal(err)
		}
		if list.Servers[0].State == "fail" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(list.Servers[0].Logs) == 0 {
		t.Fatal("missing MCP failure log")
	}
	send(v.RemoveMCP("sample", true), proto.MethodMCPRemove)
	hooks := send(v.SaveHook("", "Stop", "", "echo fixture", true), proto.MethodHooksSave).(proto.HooksList)
	if len(hooks.Hooks) != 1 || hooks.Hooks[0].Command != "echo fixture" {
		t.Fatal(hooks)
	}
	src := t.TempDir()
	s3Write(t, filepath.Join(src, "plugin.json"), `{"name":"local-fixture"}`)
	plugins := send(v.InstallPlugin(src, true), proto.MethodPluginInstall).(proto.PluginList)
	if len(plugins.Plugins) != 1 || !plugins.Plugins[0].Project {
		t.Fatal(plugins)
	}
	plugins = send(v.TogglePlugin("local-fixture", false), proto.MethodPluginToggle).(proto.PluginList)
	if plugins.Plugins[0].Enabled {
		t.Fatal("plugin still enabled")
	}
	plugins = send(v.RemovePlugin("local-fixture"), proto.MethodPluginRemove).(proto.PluginList)
	if len(plugins.Plugins) != 0 {
		t.Fatal(plugins)
	}
	f := v.AutomationForm("")
	if f.Enabled {
		t.Fatal("new schedule enabled")
	}
	f.Name, f.Prompt, f.Enabled = "sample", "fixture", true
	if _, err := v.NextRun(f.Trigger); err != nil {
		t.Fatal(err)
	}
	a := send(v.SaveAutomation(f), proto.MethodAutomationUpsert).(proto.Automation)
	if a.Enabled || !a.NextRunAt.IsZero() {
		t.Fatal(a)
	}
	v.s.c.Automations = &proto.AutomationList{Items: []proto.Automation{a}}
	a = send(v.EnableAutomation(a.ID, true), proto.MethodAutomationUpsert).(proto.Automation)
	if !a.Enabled || !a.ScheduleApproved || a.NextRunAt.IsZero() {
		t.Fatal(a)
	}
	v.s.c.Automations.Items[0] = a
	f = v.AutomationForm(a.ID)
	f.Prompt = "different"
	a = send(v.SaveAutomation(f), proto.MethodAutomationUpsert).(proto.Automation)
	if a.Enabled || a.ScheduleApproved {
		t.Fatal("modified prompt retained schedule approval")
	}
}

type s3Picker struct {
	Host
	dir string
}

func (p s3Picker) ChooseFolder(context.Context) (string, error) { return p.dir, nil }
func TestS3LegacyInspection(t *testing.T) {
	v, dir := s3Service(t)
	v.s.host = s3Picker{dir: dir}
	path := filepath.Join(dir, "old.db")
	if _, err := v.InspectLegacyDB(t.Context(), path); err == nil {
		t.Fatal("missing database accepted")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`CREATE TABLE settings(key TEXT,value BLOB); INSERT INTO settings VALUES('draft:s','hello'),('note:p:n','{"text":"fixture"}'),('credentials','SECRET_FIXTURE'),('approvals','SECRET_FIXTURE');`)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := v.InspectLegacyDB(t.Context(), path)
	if err != nil || len(result.Notes) != 2 {
		t.Fatal(result, err)
	}
	raw, err := json.Marshal(result)
	if err != nil || bytes.Contains(raw, []byte("SECRET_FIXTURE")) {
		t.Fatal("unexpected settings exported")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("changed legacy DB")
	}
	if _, err := v.ExportLegacyNotes(t.Context(), "../outside", "fixture", "md"); err == nil {
		t.Fatal("unsafe name")
	}
	s3Write(t, filepath.Join(dir, "notes.md"), "old")
	paths, err := v.ExportLegacyNotes(t.Context(), "notes", "fixture", "md")
	if err != nil || len(paths) != 1 || filepath.Base(paths[0]) != "notes 2.md" {
		t.Fatal(paths, err)
	}
}

type s3Desktop struct {
	Host
	ids []string
}

func (*s3Desktop) Active() bool                   { return false }
func (*s3Desktop) Badge(int)                      {}
func (*s3Desktop) Appearance(string)              {}
func (*s3Desktop) SetAwake(bool)                  {}
func (d *s3Desktop) NotifyAsk(id, _, _, _ string) { d.ids = append(d.ids, id) }
func (d *s3Desktop) Notify(id, _, _ string)       { d.ids = append(d.ids, id) }

func TestS3RunNotifications(t *testing.T) {
	v, _ := s3Service(t)
	d := &s3Desktop{}
	v.s.host = d
	v.s.watch()
	for _, run := range []proto.Automation{
		{ID: "task", LastSessionID: "first", LastStatus: "waiting", Notify: "attention"},
		{ID: "task", LastSessionID: "first", LastStatus: "ok", Notify: "attention"},
		{ID: "task", LastSessionID: "second", LastStatus: "error"},
		{ID: "task", LastStatus: "error"},
		{ID: "task", LastSessionID: "silent", LastStatus: "waiting", Notify: "off"},
	} {
		raw, err := json.Marshal(run)
		if err != nil {
			t.Fatal(err)
		}
		v.s.c.Receive(proto.Frame{Type: proto.FrameEvent, Event: &proto.Event{Type: proto.EventAutomation, Data: raw}})
		v.s.watch()
	}
	if !slices.Equal(d.ids, []string{"first", "second", "auto:task"}) {
		t.Fatal(d.ids)
	}
	if err := v.OpenSession(d.ids[0]); err != nil {
		t.Fatal(err)
	}
	select {
	case cmds := <-v.s.out:
		if len(cmds) != 1 || !bytes.Contains(cmds[0].Params, []byte(`"first"`)) {
			t.Fatal(cmds)
		}
	default:
		t.Fatal("no session request")
	}
}
