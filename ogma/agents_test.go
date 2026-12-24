package ogma

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/shqingda/versta/host/store"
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
	got := strings.Join(claudeArgs([]string{"--append-system-prompt", "mine"}, claudeTurnInfo{mode: "auto", model: "sonnet", resume: "abc"}), " ")
	want := "--append-system-prompt mine -p --input-format stream-json --output-format stream-json --verbose --permission-mode acceptEdits --permission-prompt-tool stdio --model sonnet --resume abc"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if a := claudeArgs(nil, claudeTurnInfo{}); !slices.Contains(a, strings.TrimSpace(loomkitPrompt)) {
		t.Fatalf("no panel instructions: %v", a)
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

// An installed agent the user never set up can be used; one turned off, or a
// protected one nobody turned on, cannot.
func TestInstalledAgentIsOn(t *testing.T) {
	bins := t.TempDir()
	for _, n := range []string{"codex", "pi", "claude"} {
		if err := os.WriteFile(filepath.Join(bins, n), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bins)
	st, err := store.Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, Home: t.TempDir(), Command: []string{"/usr/bin/false"}})
	if _, err := s.host.SetSettings(t.Context(), proto.Settings{External: []proto.ExternalAgent{{ID: "pi"}}}); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{"codex": true, "pi": false, "claude": false, "grok": false} {
		if _, err := s.externalPath(t.Context(), id); (err == nil) != want {
			t.Errorf("%s: %v", id, err)
		}
	}
}

// An agent that is not signed in says so; the list is asked for again as soon
// as its sign-in changes.
func TestSignedOutAgent(t *testing.T) {
	bins, home := t.TempDir(), t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = --list-models ] || exit 1\n" +
		"if [ -f \"$PI_CODING_AGENT_DIR/auth.json\" ]; then printf 'provider model\\nxai grok\\n'; else echo 'No models available. Use /login' >&2; fi\n"
	if err := os.WriteFile(filepath.Join(bins, "pi"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bins+":/bin:/usr/bin")
	t.Setenv("PI_CODING_AGENT_DIR", home)
	st, err := store.Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, Home: t.TempDir(), Command: []string{"/usr/bin/false"}})
	for range 2 { // asked, then remembered
		if _, err := s.listExternalModels(t.Context(), "pi"); err != errSignedOut {
			t.Fatalf("signed out: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if models, err := s.listExternalModels(t.Context(), "pi"); err != nil || len(models) != 1 || models[0].ID != "xai/grok" {
		t.Fatalf("signed in: %v %v", models, err)
	}
}

// Pi's quota is read from the provider's own agent, and only for a subscription.
func TestPiQuota(t *testing.T) {
	bins := t.TempDir()
	for name, script := range map[string]string{
		"pi":   `echo "{\"status\":\"ready\",\"authType\":\"$PI_TEST_AUTH\"}"`,
		"grok": `[ "$1" = usage ] && printf '%s\n' "$GROK_TEST_USAGE"`,
	} {
		if err := os.WriteFile(filepath.Join(bins, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bins+":/bin:/usr/bin")
	t.Setenv("GROK_TEST_USAGE", "Weekly limit 30% left")
	st, err := store.Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, Home: t.TempDir(), Command: []string{"/usr/bin/false"}})
	t.Setenv("PI_TEST_AUTH", "oauth")
	if q := s.externalEngineQuota(t.Context(), "pi/xai"); q.Status != "" || q.RemainingPct < 0 {
		t.Errorf("subscription: %+v", q)
	}
	if q := s.externalEngineQuota(t.Context(), "pi/deepseek"); q.Status != "unsupported" {
		t.Errorf("no quota: %+v", q)
	}
	t.Setenv("PI_TEST_AUTH", "api_key")
	if q := s.externalEngineQuota(t.Context(), "pi/xai"); q.Status != "unsupported" {
		t.Errorf("key: %+v", q)
	}
}
