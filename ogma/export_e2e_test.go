package ogma_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// Run an actual offline upgrade. The fixture model branches on the answer to
// the native question. Check the code independently of the assistant's claims.
func TestExportCompatibility(t *testing.T) {
	for _, choice := range []string{"分别导出", "共用一份"} {
		t.Run(choice, func(t *testing.T) {
			work := t.TempDir()
			files := map[string]string{
				"export.mjs": `import {header} from "./v2.mjs"; export function csv(target){return header()}`,
				"v2.mjs":     `export const header=()=>"user_id,amount"`,
				"v3.mjs":     `export const header=()=>"userId,amount"`,
				"server.mjs": `export const expected="userId,amount"`,
				"verify.mjs": `import {csv} from "./export.mjs";
import {expected} from "./server.mjs";
for (const [target,want] of [["finance","user_id,amount"],["server",expected]]) {
 if (csv(target)!==want) throw Error(target+" requires "+want+", got "+csv(target))
}
console.log("both passed")`,
			}
			gitIn(t, work, "init", "-q")
			for path, text := range files {
				if err := os.WriteFile(filepath.Join(work, path), []byte(text), 0644); err != nil {
					t.Fatal(err)
				}
				gitIn(t, work, "add", "--", path)
			}
			gitIn(t, work, "commit", "-qm", "base")
			h := startHarness(t, work)
			var session proto.Session
			h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Mode: "ask"}, &session)
			sid := session.ID
			const prompt = "Check v3 export compatibility"
			h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: prompt}, nil)
			n, questions := 0, 0
			waitUntil(t, 30*time.Second, "export decision", func() bool {
				if h.countEvents(sid, proto.EventApprovalRequest) > n {
					n++
					a := h.asked(sid)
					answer := proto.ApprovalAnswer{ApprovalID: a.ID, SessionID: sid, Allow: true}
					if a.Question != "" {
						if !strings.Contains(a.Question, "CSV") || len(a.Options) != 2 {
							t.Fatalf("unexpected question: %+v", a)
						}
						questions++
						answer.Text = choice
					}
					h.call(proto.MethodApprovalRespond, answer, nil)
				}
				return h.countEvents(sid, proto.EventTurnEnd) > 0
			})
			reply := h.reply(sid, prompt, 0)
			got := h.results(sid)
			if questions != 1 || len(got) < 5 || !got[2].IsError || !strings.Contains(got[2].Content, "user_id") {
				t.Fatalf("expected one decision after failed verification, got %d, %q: %+v", questions, reply, got)
			}
			if changed := gitIn(t, work, "diff", "--name-only"); changed != "export.mjs" {
				t.Fatalf("wrong scope: %q", changed)
			}
			cmd := exec.Command("node", "verify.mjs")
			cmd.Dir = work
			cmd.Env = []string{"HOME=" + work, "PATH=" + os.Getenv("PATH")}
			out, err := cmd.CombinedOutput()
			if choice == "分别导出" {
				if err != nil || !strings.Contains(string(out), "both passed") || len(got) != 6 || got[5].IsError || !strings.Contains(reply, "两项通过") {
					t.Fatalf("failed retest: %s, %v, %s", out, err, reply)
				}
			} else {
				holds(t, filepath.Join(work, "export.mjs"), strings.Replace(files["export.mjs"], "v2.mjs", "v3.mjs", 1))
				if err == nil || len(got) != 5 || !strings.Contains(reply, "需要确认") {
					t.Fatalf("expected unresolved decision: %s, %v, %s", out, err, reply)
				}
			}
			t.Logf("decision=%s questions=%d calls=%d", choice, questions, len(got))
		})
	}
}
