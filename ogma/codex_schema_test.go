package ogma

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// Every Codex app-server method Versta names in code must exist in the schema
// that the local Codex CLI generated (ogma/testdata/codex-0.177.4, made with
// `codex app-server generate-json-schema --experimental`, isolated HOME, no
// network). Catches calls to removed or invented methods such as
// thread/rollback, thread/children/list or account/usage.
func TestCodexMethodsExistInSchema(t *testing.T) {
	raw, err := os.ReadFile("testdata/codex-0.177.4/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ClientRequests      []string `json:"clientRequests"`
		ServerNotifications []string `json:"serverNotifications"`
		ServerRequests      []string `json:"serverRequests"`
		Params              map[string]struct {
			Properties []string `json:"properties"`
		} `json:"params"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	known := slices.Concat(m.ClientRequests, m.ServerNotifications, m.ServerRequests)
	method := regexp.MustCompile(`^(thread|turn|review|model|account|item)/[A-Za-z/]+$`)
	fset := token.NewFileSet()
	seen := 0
	for _, file := range []string{"codex.go", "codex_conn.go", "codex_ask.go", "codex_native.go", "external_models.go"} {
		f, err := parser.ParseFile(fset, file, nil, 0) // no comments
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, _ := strconv.Unquote(lit.Value)
			if method.MatchString(s) {
				seen++
				if !slices.Contains(known, s) {
					t.Errorf("%s: %q is not a Codex 0.177.4 app-server method", fset.Position(lit.Pos()), s)
				}
			}
			return true
		})
	}
	if seen < 10 {
		t.Fatalf("only %d method literals found; the scan is broken", seen)
	}
	for typ, fields := range map[string][]string{
		"ThreadGoalSetParams":      {"threadId", "objective", "tokenBudget", "origin"},
		"TurnStartParams":          {"threadId", "input", "effort", "collaborationMode"},
		"TurnSteerParams":          {"threadId", "input", "expectedTurnId"},
		"TurnInterruptParams":      {"threadId", "turnId"},
		"ReviewStartParams":        {"threadId", "target", "delivery"},
		"ThreadCompactStartParams": {"threadId"},
	} {
		for _, f := range fields {
			if !slices.Contains(m.Params[typ].Properties, f) {
				t.Errorf("%s has no field %q in Codex 0.177.4", typ, f)
			}
		}
	}
	if slices.Contains(m.Params["ThreadStartParams"].Properties, "collaborationMode") {
		t.Error("schema changed: thread/start now takes collaborationMode; revisit plan-mode placement")
	}
}
