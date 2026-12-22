package ogma

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// The protocol log, when the user turns it on in settings, keeps what an
// external agent sends about usage, limits and state, to learn what its
// messages carry (Grok's x.ai/usageUpdate, say). It never keeps what was
// said or done: message and thought chunks, tool calls, plans and
// permission requests are kept by name only, and any string under a key
// that may hold a secret or an address is blanked. It stays on this Mac.

// protocolLogKeep is the most a log file grows to before it is started over.
const protocolLogKeep = 4 << 20

// contentUpdates are session/update kinds that carry the conversation.
var contentUpdates = map[string]bool{
	"agent_message_chunk": true, "agent_thought_chunk": true, "user_message_chunk": true,
	"tool_call": true, "tool_call_update": true, "plan": true, "diff": true,
}

// contentMethods carry commands, file contents or the conversation.
var contentMethods = map[string]bool{
	"session/request_permission": true, "fs/read_text_file": true, "fs/write_text_file": true,
	"terminal/create": true, "terminal/output": true, "session/prompt": true,
	"item/agentMessage/delta": true, "item/plan/delta": true, "item/completed": true, "item/started": true,
	"item/commandExecution/requestApproval": true, "item/fileChange/requestApproval": true,
	"item/tool/requestUserInput": true, "mcpServer/elicitation/request": true, "item/permissions/requestApproval": true,
	"turn/plan/updated": true, "turn/diff/updated": true, "thread/goal/updated": true, "item/commandExecution/terminalInteraction": true,
	"item/commandExecution/outputDelta": true, "item/reasoning/textDelta": true, "item/reasoning/summaryTextDelta": true,
}

var secretKey = regexp.MustCompile(`(?i)token|key|secret|auth|password|cookie|email|bearer|session_?id|account_?id|user_?id|url|path|cwd|text|content|prompt|title|name`)

type protocolLog struct {
	mu   sync.Mutex
	f    *os.File
	size int64
}

// protocolLog opens engine's protocol log when the user has it on.
func (s *Server) protocolLog(ctx context.Context, engine string) *protocolLog {
	set, err := s.host.Settings(ctx)
	if err != nil || !set.ProtocolLog || engine == "" {
		return nil
	}
	return openProtocolLog(s.opts.ProtocolLogDir, engine)
}

// openProtocolLog opens engine's log in dir, or returns nil when logging is
// off (dir is "").
func openProtocolLog(dir, engine string) *protocolLog {
	if dir == "" {
		return nil
	}
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	path := filepath.Join(dir, engine+".jsonl")
	if st, err := os.Stat(path); err == nil && st.Size() > protocolLogKeep {
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil
	}
	st, _ := f.Stat()
	return &protocolLog{f: f, size: st.Size()}
}

func (l *protocolLog) Close() {
	if l != nil {
		_ = l.f.Close()
	}
}

// Line records one message the agent sent, as read off its output.
func (l *protocolLog) Line(raw []byte) {
	if l == nil {
		return
	}
	var m struct {
		ID     json.RawMessage `json:"id,omitempty"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(raw, &m) != nil || m.Method == "" {
		return // responses answer Versta's own requests
	}
	rec := map[string]any{"at": time.Now().UTC().Format(time.RFC3339Nano), "method": m.Method}
	if len(m.ID) > 0 {
		rec["request"] = true
	}
	switch {
	case contentMethods[m.Method]:
		// By name only.
	case m.Method == "session/update":
		var p struct {
			Update map[string]any `json:"update"`
		}
		_ = json.Unmarshal(m.Params, &p)
		kind, _ := p.Update["sessionUpdate"].(string)
		rec["update"] = kind
		if !contentUpdates[kind] {
			delete(p.Update, "sessionUpdate")
			rec["params"] = scrub(p.Update)
		}
	default:
		var p any
		if json.Unmarshal(m.Params, &p) == nil {
			rec["params"] = scrub(p)
		}
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.size > protocolLogKeep {
		return
	}
	n, _ := l.f.Write(append(b, '\n'))
	l.size += int64(n)
}

// scrub blanks every string held under a key that may name a secret, a
// person, a place on disk or what was said; numbers, booleans and the
// shape stay, which is what the log is for.
func scrub(v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if s, ok := e.(string); ok {
				if secretKey.MatchString(k) || len(s) > 200 {
					x[k] = "…"
				}
				continue
			}
			x[k] = scrub(e)
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = scrub(e)
		}
		return x
	case string:
		if len(x) > 200 || strings.Contains(x, "/") {
			return "…"
		}
	}
	return v
}
