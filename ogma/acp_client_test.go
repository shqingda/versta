package ogma

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

func TestACPCompatSilenceAndAcceptance(t *testing.T) {
	// How long the agent may be silent. A busy machine takes a while to start
	// it, so this is far more than an answer needs; "slow stream" and
	// "approval" take longer than this in all.
	const limit = time.Second
	const init = `read -r line
echo '{"id":1,"result":{"protocolVersion":2}}'
read -r line
echo '{"id":2,"result":{}}'
read -r line
`
	const ack = `echo '{"id":3,"result":{}}'
`
	const idle = `echo '{"method":"session/update","params":{"sessionId":"s","update":{"sessionUpdate":"state_update","state":{"state":"idle","stopReason":"end_turn"}}}}'
`
	const permission = `echo '{"method":"session/request_permission","id":101,"params":{"sessionId":"s","toolCall":{"title":"test"},"options":[{"optionId":"yes","kind":"allow_once"}]}}'
read -r response
case "$response" in *yes*) ;; *) exit 1 ;; esac
`
	for _, tc := range []struct {
		name, script               string
		accepted, timeout, success bool
	}{
		{"initialize silence", "exec sleep 30", false, true, false},
		{"prompt silence", init + "exec sleep 30", false, true, false},
		{"rejected", init + `echo '{"id":3,"error":{"message":"rejected"}}'`, false, false, false},
		{"idle silence", init + ack + "exec sleep 30", true, true, false},
		{"disconnected", init + ack, true, false, false},
		{"approval", init + permission + ack + idle, true, false, true},
		{"slow stream", init + ack + strings.Repeat("sleep 0.15\necho '{\"method\":\"session/update\",\"params\":{\"sessionId\":\"s\",\"update\":{\"sessionUpdate\":\"agent_thought_chunk\"}}}'\n", 8) + idle, true, false, true},
		{"completed", init + ack + idle, true, false, true},
		{"v1", strings.Replace(init, "Version\":2", "Version\":1", 1) + ack, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			st, err := store.Open(filepath.Join(dir, "v.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			s := New(Options{Store: st, UserDir: dir})
			defer s.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 20*limit)
			defer cancel()
			key := store.HistorySeedKey("id")
			if err := st.SetSetting(ctx, key, []byte("restore")); err != nil {
				t.Fatal(err)
			}
			turn := externalTurn{s: s, x: store.Session{ID: "id", RemoteID: "s", Cwd: dir}, path: "/bin/sh", accepted: make(chan error, 1), seed: []byte("restore")}
			if err := os.WriteFile(filepath.Join(dir, "agent.sh"), []byte(tc.script+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if tc.name == "approval" {
				go func() {
					for ctx.Err() == nil {
						s.mu.Lock()
						var id string
						for k := range s.approvals {
							id = k
							break
						}
						s.mu.Unlock()
						if id != "" {
							time.Sleep(limit + limit/5)
							_ = s.answerApproval(ctx, proto.ApprovalAnswer{SessionID: "id", ApprovalID: id, Allow: true})
							return
						}
						time.Sleep(time.Millisecond)
					}
				}()
			}
			err = turn.runACPTimed(ctx, "fake", []string{"agent.sh"}, "prompt", nil, limit, limit)
			if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) != tc.timeout || (err == nil) != tc.success {
				t.Fatalf("unexpected outcome: %v, parent=%v", err, ctx.Err())
			}
			seed, err := st.Setting(ctx, key)
			if err != nil || (turn.accepted == nil) != tc.accepted || (len(seed) == 0) != tc.accepted {
				t.Fatalf("accepted=%v, seed=%q, err=%v", turn.accepted == nil, seed, err)
			}
		})
	}
}
