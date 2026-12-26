package ogma

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/acp-go/state"
	"github.com/shqingda/versta/proto"
)

// testdata/contract.json is what Ogma really sends, written by its own test
// (tests/versta-contract.test.ts): a change there has to be read here too.
func TestContractWithOgma(t *testing.T) {
	data, err := os.ReadFile("testdata/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	theirs := filepath.Join("..", "..", "ogma", "tests", "contract", "versta.json")
	if there, err := os.ReadFile(theirs); err == nil && !bytes.Equal(there, data) {
		t.Errorf("Ogma's messages changed: copy %s here", theirs)
	}
	type ask struct {
		Call    json.RawMessage              `json:"call"`
		Request acp.RequestPermissionRequest `json:"request"`
	}
	var c struct {
		Command ask          `json:"permissionCommand"`
		Write   ask          `json:"permissionWrite"`
		Usage   contextReply `json:"contextUsage"`
		Compact compactReply `json:"compact"`
		Retry   struct {
			Method string    `json:"method"`
			Params retryNote `json:"params"`
		} `json:"retry"`
	}
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	read := func(a ask) proto.Approval {
		t.Helper()
		var update acp.SessionUpdate
		if err := json.Unmarshal(a.Call, &update); err != nil {
			t.Fatal(err)
		}
		s := state.New("session")
		s.ApplyUpdate(update)
		for _, call := range s.ToolCalls {
			return approvalFromPermission("id", &a.Request, call)
		}
		t.Fatal("no call was read")
		return proto.Approval{}
	}
	// Both reasons are put for the user, the one that only repeats the call left out.
	if a := read(c.Command); a.Reason != "It runs without the sandbox: with network and access outside the workspace." || a.Kind != "exec" || a.Tool != "shell" || a.Command != "echo hi" || a.CallID != "call-1" || !ruleCall(a).Unrestricted ||
		findOption(c.Command.Request.Options, acp.PermissionOptionKindAllowAlways) != "" {
		t.Errorf("command: %+v", a)
	}
	a := read(c.Write)
	if a.Kind != "write" || a.Tool != "write_file" || a.Command != "" || !slices.Equal(a.Paths, []string{"/work/out.txt"}) || a.Reason != "" {
		t.Errorf("write: %+v", a)
	}
	for _, x := range []struct {
		ans  proto.ApprovalAnswer
		want acp.PermissionOptionID
	}{{proto.ApprovalAnswer{Allow: true}, "allow_once"}, {proto.ApprovalAnswer{Allow: true, Always: true}, "allow_session"}, {proto.ApprovalAnswer{}, "reject_once"}} {
		if got := findOptionOf(buildPermissionResponse(c.Write.Request.Options, x.ans)); got != x.want {
			t.Errorf("%+v answers %q", x.ans, got)
		}
	}
	if u := c.Usage.usage(); u != (proto.ContextUsage{Window: 32000, Used: 1, System: 2, Tools: 3, Messages: 4, Images: 5, CompactAt: 16320}) {
		t.Errorf("usage: %+v", u)
	}
	if c.Compact.SessionID == "" || c.Compact.Summary == "" {
		t.Errorf("compact: %+v", c.Compact)
	}
	if c.Retry.Method != "_ogma/session/retry" || c.Retry.Params != (retryNote{"session", 1, 5, "503 busy"}) {
		t.Errorf("retry: %+v", c.Retry)
	}
}

func findOptionOf(r *acp.RequestPermissionResponse) acp.PermissionOptionID {
	b, _ := json.Marshal(r)
	var v struct {
		Outcome struct {
			OptionID acp.PermissionOptionID `json:"optionId"`
		} `json:"outcome"`
	}
	_ = json.Unmarshal(b, &v)
	return v.Outcome.OptionID
}
