package host

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestRulesRequireExactOperationInProject(t *testing.T) {
	cmd := Call{Tool: "shell", Exec: true, Project: "/one", Command: "npm run test --token=private"}
	r := RuleFor(cmd)
	encoded, _ := json.Marshal(r)
	if !RuleAllows(r, cmd) || strings.Contains(string(encoded), "private") {
		t.Fatalf("unexpected grant %s", encoded)
	}
	for _, edit := range []func(*Call){
		func(c *Call) { c.Project = "/two" }, func(c *Call) { c.Command = "npm run build" },
		func(c *Call) { c.Command += " --fix" }, func(c *Call) { c.Args = []byte(`{"cwd":"elsewhere"}`) },
		func(c *Call) { c.Unrestricted = true }, func(c *Call) { c.Tool = "terminal_start" },
	} {
		other := cmd
		edit(&other)
		if RuleAllows(r, other) {
			t.Fatal("rule covered a different request")
		}
	}
	if RuleAllows(proto.Rule{Tool: "shell", Prefix: "npm run"}, cmd) {
		t.Fatal("legacy grant remained active")
	}
	read := Call{Project: "/one", Tool: "read_file", Args: []byte(`{"path":"a"}`)}
	r = RuleFor(read)
	if !RuleAllows(r, read) {
		t.Fatal("identical request did not match")
	}
	read.Args = []byte(`{"path":"b"}`)
	if RuleAllows(r, read) {
		t.Fatal("file permission crossed paths")
	}
}
