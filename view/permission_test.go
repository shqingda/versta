package view

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestAnswerOptions(t *testing.T) {
	cases := []struct {
		opt  string
		want proto.ApprovalAnswer
	}{
		{optAllow, proto.ApprovalAnswer{ApprovalID: "a", Allow: true, Command: "go test ./..."}},
		{optSession, proto.ApprovalAnswer{ApprovalID: "a", Allow: true, Always: true, Command: "go test ./..."}},
		{optAlways, proto.ApprovalAnswer{ApprovalID: "a", Allow: true, Always: true, Forever: true, Command: "go test ./..."}},
		{optReject, proto.ApprovalAnswer{ApprovalID: "a", Text: "not now"}},
	}
	for _, c := range cases {
		got, ok := answer("a", c.opt, " go test ./... ", " not now ")
		if !ok || got != c.want {
			t.Errorf("%s: %+v", c.opt, got)
		}
	}
	if _, ok := answer("a", "maybe", "", ""); ok {
		t.Error("an unknown option answered")
	}
}

func TestCommandPermission(t *testing.T) {
	ap := proto.Approval{ID: "a", CallID: "c", Tool: "shell", Kind: "exec", Command: "go test ./...", Rule: &proto.Rule{Tool: "shell", Prefix: "go test"}}
	p := permission(ap, "s", "/w/calc", false)
	if p.Subject.Type != "command" || p.Subject.Command != "go test ./..." || p.Subject.Cwd != "/w/calc" || !p.Editable {
		t.Errorf("%+v", p.Subject)
	}
	var ids []string
	for _, o := range p.Options {
		ids = append(ids, o.OptionID)
	}
	if len(ids) != 4 || ids[0] != optAllow || ids[1] != optSession || ids[2] != optAlways || ids[3] != optReject {
		t.Errorf("%v", ids)
	}
	if p.Options[2].Description == "" {
		t.Error("allow always does not say what it lets run")
	}
	// Without a rule to keep, only this once or not at all.
	ap.Rule = nil
	if p := permission(ap, "s", "/w", false); len(p.Options) != 2 {
		t.Errorf("%+v", p.Options)
	}
}

func TestBrowsingFolds(t *testing.T) {
	args := json.RawMessage(`{}`)
	es := []*client.Entry{
		{Key: 1, Role: client.Tool, Text: "read_file", CallID: "a", Done: true, Args: args},
		{Key: 2, Role: client.Tool, Text: "read_file", CallID: "b", Done: true, Args: args},
		{Key: 3, Role: client.Tool, Text: "search", CallID: "c", Done: true, Args: args},
		{Key: 4, Role: client.Tool, Text: "shell", CallID: "d", Done: true, Args: args},
	}
	tr := &transcript{c: &client.Client{}}
	for i := 0; i < len(es); {
		i = tr.row(es, i, "")
	}
	if len(tr.out) != 5 || tr.out[0].Kind != ItemFold || tr.out[0].ID != "fold:a" {
		t.Fatalf("%+v", tr.out)
	}
	for _, it := range tr.out[1:4] {
		if it.Parent != "fold:a" {
			t.Errorf("%s not in the fold", it.ID)
		}
	}
	if tr.out[4].Parent != "" || tr.out[4].Tool.Kind != KindExecute {
		t.Errorf("%+v", tr.out[4])
	}
}

func TestTextDiff(t *testing.T) {
	d := textDiff("a.go", "a\nb\nc\n", "a\nB\nc\n", 10)
	if d.Added != 1 || d.Removed != 1 || len(d.Hunks) != 1 || d.Hunks[0].Header != "@@ -10,3 +10,3 @@" {
		t.Fatalf("%+v", d)
	}
	l := d.Hunks[0].Lines
	if !reflect.DeepEqual(l[1], DiffLine{Kind: "del", Old: 11, Text: "b"}) || !reflect.DeepEqual(l[2], DiffLine{Kind: "add", New: 11, Text: "B"}) {
		t.Errorf("%+v", l)
	}
}
