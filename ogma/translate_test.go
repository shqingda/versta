package ogma

import (
	"encoding/json"
	"testing"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/proto"
)

func TestBuildPermissionResponseMetaNamespace(t *testing.T) {
	offered := []acp.PermissionOption{
		{OptionID: "allow_once", Name: "Allow once", Kind: acp.PermissionOptionKindAllowOnce},
		{OptionID: "allow_session", Name: "Allow for session", Kind: acp.PermissionOptionKindAllowAlways},
		{OptionID: "reject_once", Name: "Deny", Kind: acp.PermissionOptionKindRejectOnce},
	}

	// Rewritten command MUST be under _meta["dev.ogma/extensions"], never directly under _meta.
	resp := buildPermissionResponse(offered, proto.ApprovalAnswer{
		Allow:   true,
		Command: "echo safe",
	})
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	meta, ok := wire["_meta"].(map[string]any)
	if !ok {
		t.Fatalf("expected _meta object, got %s", raw)
	}
	if _, leaked := meta["command"]; leaked {
		t.Fatalf("command MUST NOT be placed directly under _meta: %s", raw)
	}
	ext, ok := meta[OgmaMetaKey].(map[string]any)
	if !ok {
		t.Fatalf("expected _meta[%q] object, got %s", OgmaMetaKey, raw)
	}
	if ext["command"] != "echo safe" {
		t.Fatalf("command = %v, want %q", ext["command"], "echo safe")
	}
	if _, hasReason := ext["reason"]; hasReason {
		t.Fatalf("approval should not include reason: %s", raw)
	}

	// Refusal reason MUST also be under _meta["dev.ogma/extensions"], never directly under _meta.
	deny := buildPermissionResponse(offered, proto.ApprovalAnswer{
		Allow:   false,
		Text:    "use make test instead",
		Command: "ignored on deny",
	})
	rawDeny, err := json.Marshal(deny)
	if err != nil {
		t.Fatal(err)
	}
	var denyWire map[string]any
	if err := json.Unmarshal(rawDeny, &denyWire); err != nil {
		t.Fatal(err)
	}
	denyMeta := denyWire["_meta"].(map[string]any)
	if _, leaked := denyMeta["reason"]; leaked {
		t.Fatalf("reason MUST NOT be placed directly under _meta: %s", rawDeny)
	}
	denyExt := denyMeta[OgmaMetaKey].(map[string]any)
	if denyExt["reason"] != "use make test instead" {
		t.Fatalf("reason = %v, want %q", denyExt["reason"], "use make test instead")
	}
	if _, hasCmd := denyExt["command"]; hasCmd {
		t.Fatalf("denial must not carry command: %s", rawDeny)
	}
}

func TestNormalizeTool(t *testing.T) {
	name, args := normalizeTool("edit_file", json.RawMessage(`{"path":"a.go","oldText":"foo","newText":"bar","replaceAll":true}`))
	if name != "edit_file" {
		t.Fatalf("name = %q", name)
	}
	var m map[string]any
	if err := json.Unmarshal(args, &m); err != nil {
		t.Fatal(err)
	}
	if m["old_text"] != "foo" || m["new_text"] != "bar" || m["replace_all"] != true {
		t.Fatalf("unexpected normalized args: %s", args)
	}
	if _, ok := m["oldText"]; ok {
		t.Fatalf("oldText should be renamed: %s", args)
	}

	name, _ = normalizeTool("list_files", json.RawMessage(`{"glob":"*.go"}`))
	if name != "list_dir" {
		t.Fatalf("list_files mapped to %q, want list_dir", name)
	}
	name, _ = normalizeTool("subagent", json.RawMessage(`{"task":"check"}`))
	if name != "task" {
		t.Fatalf("subagent mapped to %q, want task", name)
	}
}

func TestExtractToolContent(t *testing.T) {
	contents := []acp.ToolCallContent{
		{Variant: &acp.Content{Content: acp.TextBlock("Edited a.go")}},
		{Variant: &acp.Diff{Patch: &acp.DiffPatch{Format: "git_patch", Text: "--- a/a.go\n+++ b/a.go\n"}}},
	}
	text, diff := extractToolContent(contents)
	if text != "Edited a.go" {
		t.Fatalf("text = %q", text)
	}
	if diff != "--- a/a.go\n+++ b/a.go\n" {
		t.Fatalf("diff = %q", diff)
	}
}

func TestFormQuestions(t *testing.T) {
	title := "Pick a color"
	form := &acp.ElicitationFormMode{
		Message: "Answer the questions",
		RequestedSchema: acp.ElicitationSchema{
			Type: acp.ElicitationSchemaTypeObject,
			Properties: map[string]acp.ElicitationPropertySchema{
				"color": {Variant: &acp.StringPropertySchema{Title: &title, Enum: []string{"red", "blue"}}},
			},
		},
	}
	form.RequestedSchema.Properties["age"] = acp.ElicitationPropertySchema{Variant: &acp.StringPropertySchema{}}
	form.RequestedSchema.Properties["name"] = acp.ElicitationPropertySchema{Variant: &acp.StringPropertySchema{}}
	form.RequestedSchema.Required = []string{"name", "color"}
	qs := formQuestions(form)
	if len(qs) != 3 || qs[0].key != "name" || qs[1].key != "color" || qs[2].key != "age" {
		t.Fatalf("questions out of order: %+v", qs)
	}
	if a := qs[1].approval; a.Kind != "question" || a.Question != "Pick a color" || len(a.Options) != 2 || len(qs[0].approval.Options) != 0 {
		t.Fatalf("unexpected questions: %+v", qs)
	}
}

// 编号会变，规则里要用固定的名字；服务器名有包含关系时取最长的。
func TestMCPToolName(t *testing.T) {
	servers := []string{"git", "git hub"}
	for name, want := range map[string]string{
		"mcp1_git_log":       "mcp__git__log",
		"mcp12_git_hub_list": "mcp__git_hub__list",
		"mcp1_other_list":    "mcp1_other_list",
		"read_file":          "read_file",
	} {
		if got := mcpToolName(name, servers); got != want {
			t.Errorf("%s = %s, want %s", name, got, want)
		}
	}
}
