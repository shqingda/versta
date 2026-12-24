package ogma_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// The protocol log keeps what Grok reports about usage, with secrets and
// the conversation left out, and only while the user has it on.
func TestProtocolLogKeepsUsageNotContent(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "grok")
	script := `#!/bin/sh
echo "ARGS $*" >> ` + filepath.Join(dir, "in.log") + `
[ "$1" = acp ] || exit 0
while IFS= read -r line; do
  printf '%s\n' "$line" >> ` + filepath.Join(dir, "in.log") + `
  id=$(printf '%s\n' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
  case "$line" in
    *'"method":"initialize"'*) echo '{"jsonrpc":"2.0","id":'$id',"result":{"protocolVersion":1}}' ;;
    *'"method":"session/resume"'*) echo '{"jsonrpc":"2.0","id":'$id',"result":{}}' ;;
    *'"method":"session/new"'*) echo '{"jsonrpc":"2.0","id":'$id',"result":{"sessionId":"g1"}}' ;;
    *'"method":"session/prompt"'*)
      echo '{"jsonrpc":"2.0","method":"_x.ai/usageUpdate","params":{"sessionId":"g1","email":"me@example.com","apiKey":"xai-SECRET","planUsage":{"period":"weekly","usedPercent":42,"resetsAtMs":1900000000000}}}'
      echo '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"g1","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"the private answer"}}}}'
      echo '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"g1","update":{"sessionUpdate":"usage_update","used":1200,"size":200000}}}'
      echo '{"jsonrpc":"2.0","id":'$id',"result":{"stopReason":"end_turn"}}'
      ;;
  esac
done
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(dir, "logs")
	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"), func(o *ogma.Options) { o.ProtocolLogDir = logs })
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "grok", Enabled: true, Path: bin}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "grok"}, &sess)

	h.answer(sess.ID, "first")
	if _, err := os.Stat(filepath.Join(logs, "grok.jsonl")); !os.IsNotExist(err) {
		t.Fatal("a log was kept with the switch off")
	}

	h.call(proto.MethodSetSettings, proto.Settings{ProtocolLog: true, External: []proto.ExternalAgent{{ID: "grok", Enabled: true, Path: bin}}}, nil)
	h.answer(sess.ID, "second")
	b, err := os.ReadFile(filepath.Join(logs, "grok.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{`"method":"_x.ai/usageUpdate"`, `"usedPercent":42`, `"period":"weekly"`, `"update":"usage_update"`, `"used":1200`, `"update":"agent_message_chunk"`} {
		if !strings.Contains(got, want) {
			t.Errorf("log lacks %s:\n%s", want, got)
		}
	}
	for _, leak := range []string{"me@example.com", "xai-SECRET", "private answer", "second", work} {
		if strings.Contains(got, leak) {
			t.Errorf("log keeps %q:\n%s", leak, got)
		}
	}
	if st, _ := os.Stat(filepath.Join(logs, "grok.jsonl")); st.Mode().Perm() != 0o600 {
		t.Errorf("log readable by others: %v", st.Mode())
	}
}
