package ogma

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/host/store"
)

// externalAnswer runs a turn of a shell script standing in for an agent.
func externalAnswer(t *testing.T, script string, run func(*externalTurn) error) (string, error) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "v.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s := New(Options{Store: st, UserDir: dir})
	defer s.Close()
	bin := filepath.Join(dir, "agent")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	turn := &externalTurn{s: s, x: store.Session{ID: "id", Cwd: dir}, path: bin, accepted: make(chan error, 1)}
	err = run(turn)
	return turn.answer.String(), err
}

// The lines are those of pi 1.10: each model call is a turn of its own, and
// the agent goes on after the first one's tools.
func TestPiAnswer(t *testing.T) {
	const start = `read -r line
echo '{"id":"1","type":"response","command":"get_state","success":true,"data":{}}'
read -r line
echo '{"id":"2","type":"response","command":"prompt","success":true,"data":{"disposition":"started"}}'
echo '{"type":"agent_start"}'
`
	say := func(text string) string {
		return `echo '{"type":"turn_start"}'
echo '{"type":"message_start","message":{"role":"assistant"}}'
echo '{"type":"message_update","assistantMessageEvent":{"type":"thinking_delta","contentIndex":0,"delta":"hidden"}}'
echo '{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":1,"delta":"` + text + `"}}'
echo '{"type":"message_update","assistantMessageEvent":{"type":"text_delta","contentIndex":1,"delta":"."}}'
echo '{"type":"message_end","message":{"role":"assistant","stopReason":"toolUse"}}'
echo '{"type":"turn_end","message":{"role":"assistant"}}'
`
	}
	fail := `echo '{"type":"message_end","message":{"role":"assistant","stopReason":"error","errorMessage":"over quota"}}'
`
	end := func(retry string) string {
		return `echo '{"type":"agent_end","messages":[],"willRetry":` + retry + `}'
`
	}
	for _, tc := range []struct{ name, script, want, fails string }{
		{"two calls", say("First") + say("Second") + end("false"), "First.\n\nSecond.", ""},
		{"failed call", fail + end("false"), "", "Pi: over quota"},
		{"failed, then retried", fail + end("true") + say("Done") + end("false"), "Done.", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := externalAnswer(t, start+tc.script+"exec sleep 30\n", func(x *externalTurn) error { return x.pi(t.Context(), "go", nil) })
			msg := ""
			if err != nil {
				msg = err.Error()
			}
			if got != tc.want || msg != tc.fails {
				t.Errorf("answer %q, error %q; want %q, %q", got, msg, tc.want, tc.fails)
			}
		})
	}
}

// What an agent says before and after a tool call are two paragraphs.
func TestACPAnswerAroundToolCalls(t *testing.T) {
	update := func(u string) string {
		return `echo '{"method":"session/update","params":{"sessionId":"s","update":` + u + `}}'
`
	}
	text := func(s string) string {
		return update(`{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"` + s + `"}}`)
	}
	script := `read -r line
echo '{"id":1,"result":{"protocolVersion":1}}'
read -r line
echo '{"id":2,"result":{"sessionId":"s"}}'
read -r line
` + text("Look") + text("ing.") + update(`{"sessionUpdate":"tool_call","toolCallId":"1","title":"read"}`) +
		update(`{"sessionUpdate":"tool_call_update","toolCallId":"1","status":"completed"}`) + text("Done.") +
		`echo '{"id":3,"result":{"stopReason":"end_turn"}}'
`
	got, err := externalAnswer(t, script, func(x *externalTurn) error { return x.runACPCompat(t.Context(), "fake", nil, "go", nil) })
	if err != nil || got != "Looking.\n\nDone." {
		t.Errorf("answer %q, %v", got, err)
	}
}
