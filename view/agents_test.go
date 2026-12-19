package view

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestACPHandshakeWithStandIn(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "agent")
	body := "#!/bin/sh\nread line\necho '{\"jsonrpc\":\"2.0\",\"method\":\"noise\"}'\necho '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":1,\"agentInfo\":{\"name\":\"stand-in\",\"version\":\"0.1\"}}}'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := acpHandshake(t.Context(), script, nil, []string{"X=1"})
	if err != nil || c.Name != "stand-in" || c.Protocol != 1 || c.Version != "0.1" {
		t.Fatalf("%+v %v", c, err)
	}
	bad := filepath.Join(dir, "bad")
	_ = os.WriteFile(bad, []byte("#!/bin/sh\necho oops >&2\n"), 0o755)
	if _, err := acpHandshake(t.Context(), bad, nil, nil); err == nil || !strings.Contains(err.Error(), "oops") {
		t.Fatalf("stderr reported: %v", err)
	}
}

// What a failing agent wrote to stderr is its error, whenever it arrives: after
// stdout closed, or from an agent that never exits by itself.
func TestACPHandshakeWaitsForStderr(t *testing.T) {
	for name, body := range map[string]string{
		"late":    "read line\nexec >&-\nsleep 0.3\necho oops >&2\n",
		"hanging": "read line\necho oops >&2\nexec >&-\nsleep 15\n",
		"child":   "read line\necho oops >&2\nsleep 15 >&- &\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			bin := filepath.Join(t.TempDir(), "agent")
			if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			if _, err := acpHandshake(t.Context(), bin, nil, nil); err == nil || !strings.Contains(err.Error(), "oops") {
				t.Errorf("stderr not reported: %v", err)
			}
			if d := time.Since(start); d > 10*time.Second {
				t.Errorf("took %v", d)
			}
		})
	}
}

func TestRegistryCommand(t *testing.T) {
	var dist map[string]json.RawMessage
	_ = json.Unmarshal([]byte(`{"npx":{"package":"@google/gemini-cli@0.73.0","args":["--experimental-acp"],"env":{"B":"2","A":"1"}}}`), &dist)
	kind, cmd, env, _ := registryCommand(dist)
	if kind != "npx" || strings.Join(cmd, " ") != "npx -y @google/gemini-cli@0.73.0 --experimental-acp" || strings.Join(env, ",") != "A=1,B=2" {
		t.Fatalf("%s %v %v", kind, cmd, env)
	}
	_ = json.Unmarshal([]byte(`{"npx":{"package":"$(rm -rf ~)"}}`), &dist)
	if k, c, _, _ := registryCommand(dist); k != "" || c != nil {
		t.Fatalf("unsafe package accepted: %s %v", k, c)
	}
	_ = json.Unmarshal([]byte(`{"binary":{"darwin-aarch64":{"cmd":"./no-such-agent-xyz","args":["acp"]}}}`), &dist)
	if k, c, _, ok := registryCommand(dist); k != "binary" || c != nil || ok {
		t.Fatalf("missing binary: %s %v %v", k, c, ok)
	}
}

func TestAgentSlug(t *testing.T) {
	for in, want := range map[string]string{"Gemini CLI": "gemini-cli", "  ": "agent", "Kimi/Code 2": "kimi-code-2"} {
		if got := agentSlug(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
}
