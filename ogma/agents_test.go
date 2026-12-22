package ogma

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shqingda/versta/proto"
)

func TestProtectedCLIRunsOnlyUnderItsOwnID(t *testing.T) {
	dir := t.TempDir()
	claude := filepath.Join(dir, "claude")
	if err := os.WriteFile(claude, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := checkedCLI("claude", claude); err != errProtectedCLI {
		t.Fatalf("without the user's say-so: %v", err)
	}
	if p, err := checkedCLI("claude", claude, true); err != nil || p != claude {
		t.Fatalf("turned on by the user: %q %v", p, err)
	}
	if _, err := checkedCLI("grok", claude, true); err != errProtectedCLI {
		t.Fatalf("another agent must never reach a protected binary: %v", err)
	}
}

func TestClaudeHeadlessArgs(t *testing.T) {
	got := strings.Join(claudeArgs([]string{"--add-dir", "/x"}, claudeTurnInfo{mode: "auto", model: "sonnet", resume: "abc"}), " ")
	want := "--add-dir /x -p --input-format stream-json --output-format stream-json --verbose --permission-mode acceptEdits --permission-prompt-tool stdio --model sonnet --resume abc"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if a := claudeArgs(nil, claudeTurnInfo{mode: "full", agent: proto.AgentPlan}); !slices.Contains(a, "plan") {
		t.Fatalf("plan mode: %v", a)
	}
	line, err := claudeInput("hi", []proto.Image{{MediaType: "image/png", Data: []byte{1}}})
	if err != nil || !strings.Contains(string(line), `"type":"image"`) || !strings.HasSuffix(string(line), "\n") {
		t.Fatalf("input: %s %v", line, err)
	}
}

func TestAgentDefaultsAndEnv(t *testing.T) {
	if a := agentArgs(proto.ExternalAgent{ID: "agy"}); strings.Join(a, " ") != "acp" {
		t.Fatalf("agy default args: %v", a)
	}
	if a := agentArgs(proto.ExternalAgent{ID: "agy", Args: []string{"acp", "--x"}}); len(a) != 2 {
		t.Fatalf("user args win: %v", a)
	}
	env := agentEnv([]string{"FOO=1", "bad", " =2"})
	if !slices.Contains(env, "FOO=1") || slices.Contains(env, "bad") {
		t.Fatal("env filtering")
	}
	if agentEnv(nil) != nil {
		t.Fatal("no extra env inherits")
	}
	if !isKnownExternal("acp:gemini", "") || isKnownExternal("acp:", "") || !isKnownExternal("dsh", "") {
		t.Fatal("known agents")
	}
}
