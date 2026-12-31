package view

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

const panelReply = "```loomkit\n" + `{"title":"Summary","blocks":[{"type":"app","v":1,"source":"return {view: []}","project":true}]}` + "\n```"

func panelService(t *testing.T, text string) (*Versta, string, string) {
	t.Helper()
	v, dir := s3Service(t)
	e := &client.Entry{Key: 1, Seq: 2, Role: client.Assistant, Text: text, Done: true}
	v.s.c.Turns = []client.Turn{{Seq: 1, Done: true}}
	v.s.c.Entries = []*client.Entry{e}
	return v, dir, panelKey("fixture", e)
}

func TestPanelProjectReview(t *testing.T) {
	ctx := t.Context()
	summary := strings.Replace(panelReply, `"source":"return {view: []}",`, "", 1)
	v, dir, key := panelService(t, summary)
	c := v.s.c
	c.Plan = &proto.Plan{ID: "plan", Steps: []proto.PlanStep{{Status: "completed"}, {Status: "in_progress"}}}
	s3Git(t, dir, "init", "-b", "main")
	path := filepath.Join(dir, "private file.txt")
	s3Write(t, path, "secret\n")
	initial, err := v.ReadPanelProject(ctx, "fixture", key)
	if err != nil || initial.Head != "" || initial.Branch != "main" || initial.Files != 1 || initial.Added != 1 || initial.Test != "none" || initial.Done != 1 || initial.Total != 2 {
		t.Fatalf("unborn branch: %+v %v", initial, err)
	}
	if err := v.OpenPanelProject(ctx, "fixture", key, initial.Version, "changes"); err != nil {
		t.Fatal(err)
	}
	inspect := func(test bool) {
		t.Helper()
		insp, _ := v.s.inspectorView()
		if insp == nil || insp.Tab != TabChanges || insp.Scope != ScopeUncommitted || (insp.TestRequest != 0) != test {
			t.Fatalf("wrong inspector %+v", insp)
		}
		select {
		case batch := <-v.s.out:
			if len(batch) != 1 || batch[0].Method != proto.MethodWorkspace {
				t.Fatalf("unexpected commands %+v", batch)
			}
		default:
			t.Fatal("missing workspace refresh")
		}
	}
	inspect(false)
	s3Git(t, dir, "add", "--", "private file.txt")
	s3Git(t, dir, "-c", "user.name=Demo", "-c", "user.email=demo@example.com", "commit", "-qm", "base")
	head := s3Git(t, dir, "rev-parse", "HEAD")
	check := proto.CommitTest{Cwd: dir, SessionID: "fixture", Head: head, Command: "run-private-test"}.Check(true)
	c.Workspace.Head, c.Workspace.LastCheck, c.Workspace.Refreshing = head, &check, false
	p, err := v.ReadPanelProject(ctx, "fixture", key)
	if err != nil || p.Head != head || p.Files != 0 || p.Test != "passed" {
		t.Fatalf("checked revision: %+v %v", p, err)
	}
	if err := v.OpenPanelProject(ctx, "fixture", key, p.Version, "test"); err != nil {
		t.Fatal(err)
	}
	inspect(true)
	if err := v.ShowInspector(false, ""); err != nil || v.s.insp.testSession != "" {
		t.Fatalf("closing did not clear the test request: %v", err)
	}
	c.Workspace.Refreshing = false
	s3Write(t, path, "secret1\n")
	outside := filepath.Join(t.TempDir(), "outside")
	s3Write(t, outside, "not part\nof the project\n")
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	changed, err := v.ReadPanelProject(ctx, "fixture", key)
	if err != nil || changed.Files != 2 || changed.Added != 1 || changed.Removed != 1 || changed.Test != "stale" {
		t.Fatalf("changed: %+v %v", changed, err)
	}
	b, _ := json.Marshal(changed)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "secret") || strings.Contains(string(b), dir) {
		t.Fatal("exposed project data")
	}
	if err := v.CheckPanelDraft(ctx, "fixture", key, changed.Version); err != nil {
		t.Fatal(err)
	}
	s3Write(t, path, "secret2\n")
	if v.CheckPanelDraft(ctx, "fixture", key, changed.Version) == nil || v.OpenPanelProject(ctx, "fixture", key, changed.Version, "test") == nil {
		t.Fatal("equal-sized edit did not invalidate the snapshot")
	}
}

func TestPanelDraftOnlyFromCurrentReply(t *testing.T) {
	ctx := t.Context()
	v, _, key := panelService(t, strings.Replace(panelReply, `,"project":true`, "", 1))
	c := v.s.c
	c.Current.Cwd = noProjectPath()
	if err := v.CheckPanelDraft(ctx, "fixture", key, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := v.ReadPanelProject(ctx, "fixture", key); err == nil {
		t.Fatal("local app read project")
	}
	if v.CheckPanelDraft(ctx, "other", key, "") == nil {
		t.Fatal("cross-session draft")
	}
	c.Busy = true
	if v.CheckPanelDraft(ctx, "fixture", key, "") == nil {
		t.Fatal("busy draft")
	}
	c.Busy = false
	c.Turns = append(c.Turns, client.Turn{Seq: 3, Done: true})
	if v.CheckPanelDraft(ctx, "fixture", key, "") == nil {
		t.Fatal("historical draft")
	}
	if _, ok := panelApp(panelReply + "\n" + panelReply); ok {
		t.Fatal("ambiguous app identity")
	}
	if _, ok := panelApp("````markdown\n" + panelReply + "\n````"); ok {
		t.Fatal("sample code requested access")
	}
}
