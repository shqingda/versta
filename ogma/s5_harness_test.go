package ogma_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// S5 offline coding harness (VERSTA-FINAL §9, §0.1).
//
// Each task runs through the path the app uses (Versta's ogma.Server → the
// Ogma ACP runtime → tools on a real temp repo) and is judged independently
// of what the agent says: by running the code, reading files and asking git.
// The model is the offline fixture (ogma/testdata/fixture.mjs), so this
// measures the runtime's plumbing (tool round trips, approvals, recovery,
// token accounting, latency, memory) and guards against regressions. It says
// nothing about a real model's coding ability: that needs a real model,
// which §0.1 leaves to the user to authorise.
//
// Set S5_REPORT=path to write the JSON report.

type s5Task struct {
	Name          string  `json:"name"`
	Kind          string  `json:"kind"`
	Passed        bool    `json:"passed"`
	FirstTry      bool    `json:"firstTry"`
	Interventions int     `json:"interventions"`
	ToolCalls     int     `json:"toolCalls"`
	InputTokens   int     `json:"inputTokens"`
	OutputTokens  int     `json:"outputTokens"`
	DurationMs    float64 `json:"durationMs"`
	Error         string  `json:"error,omitempty"`
}

type s5Report struct {
	Mode              string   `json:"mode"`
	RealModelVerified bool     `json:"realModelVerified"`
	Tasks             []s5Task `json:"tasks"`
	PassRate          float64  `json:"passRate"`
	FirstTryRate      float64  `json:"firstTryRate"`
	Interventions     int      `json:"interventions"`
	ToolCalls         int      `json:"toolCalls"`
	Tokens            int      `json:"tokens"`
	DurationMs        float64  `json:"durationMs"`
	OgmaRSSMiB        float64  `json:"ogmaRssMiB"`
	OgmaRSSSettledMiB float64  `json:"ogmaRssSettledMiB"`
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=h", "GIT_AUTHOR_EMAIL=h@example.test", "GIT_COMMITTER_NAME=h", "GIT_COMMITTER_EMAIL=h@example.test"}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func rssMiB(pid int) float64 {
	if pid <= 0 {
		return 0
	}
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0
	}
	kb, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return float64(int(kb/1024*100)) / 100
}

func TestS5OfflineCodingHarness(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is needed to check the tasks' code")
	}
	work := t.TempDir()
	h := startHarness(t, work)
	gitIn(t, work, "init", "-q")

	usage := func(sid string) (in, out int) {
		log, err := h.st.Events(t.Context(), sid, 0, 0, proto.EventTurnEnd)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range log {
			var end proto.TurnEnd
			_ = json.Unmarshal(e.Data, &end)
			in += end.Usage.Input
			out += end.Usage.Output
		}
		return
	}
	nodeOK := func(script string) bool {
		cmd := exec.Command("node", "--input-type=module", "-e", script)
		cmd.Dir = work
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + work}
		return cmd.Run() == nil
	}

	type task struct {
		name, kind string
		setup      func()
		prompts    []string
		check      func(sid string) bool
	}
	tasks := []task{
		{
			name: "fix-operator", kind: "bugfix",
			setup: func() {
				_ = os.WriteFile(filepath.Join(work, "math.mjs"), []byte("export const add = (a, b) => a-b;\n"), 0o644)
				gitIn(t, work, "add", ".")
				gitIn(t, work, "commit", "-qm", "base")
			},
			prompts: []string{"edit math.mjs a-b a+b"},
			check: func(string) bool {
				return nodeOK(`import {add} from "./math.mjs"; if (add(2,3) !== 5) process.exit(1)`)
			},
		},
		{
			name: "cross-file-constant", kind: "cross-file",
			setup: func() {
				_ = os.WriteFile(filepath.Join(work, "version.mjs"), []byte("export const VERSION = '1';\n"), 0o644)
				_ = os.WriteFile(filepath.Join(work, "banner.mjs"), []byte("import {VERSION} from './version.mjs';\nexport const banner = () => 'v' + VERSION;\n"), 0o644)
			},
			prompts: []string{"edit version.mjs '1' '2'", "read banner.mjs"},
			check: func(string) bool {
				return nodeOK(`import {banner} from "./banner.mjs"; if (banner() !== "v2") process.exit(1)`)
			},
		},
		{
			name: "write-and-run-test", kind: "test",
			prompts: []string{
				"write sum.test.mjs import {add} from './math.mjs'; if (add(1,1) !== 2) process.exit(1); console.log('pass');",
				"run node sum.test.mjs",
			},
			check: func(sid string) bool {
				return nodeOK(`await import("./sum.test.mjs")`) && strings.Contains(h.answer(sid, "nothing more"), "nothing more")
			},
		},
		{
			name: "git-change-isolated", kind: "git",
			prompts: []string{"write notes.txt draft"},
			check: func(string) bool {
				st := gitIn(t, work, "status", "--porcelain")
				return strings.Contains(st, "notes.txt") && gitIn(t, work, "log", "--oneline", "-n", "5") != "" &&
					!strings.Contains(gitIn(t, work, "show", "--stat", "HEAD"), "notes.txt")
			},
		},
		{
			name: "stop-then-recover", kind: "recovery",
			check: func(sid string) bool {
				ends := h.countEvents(sid, proto.EventTurnEnd)
				h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "slow"}, nil)
				time.Sleep(200 * time.Millisecond)
				h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
				waitUntil(t, 10*time.Second, "slow turn stopped", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > ends })
				h.turn(sid, "write after-stop.txt ok")
				b, err := os.ReadFile(filepath.Join(work, "after-stop.txt"))
				return err == nil && strings.TrimSpace(string(b)) == "ok"
			},
		},
		{
			name: "delegate-subagent", kind: "subagent",
			prompts: []string{"delegate"},
			check: func(sid string) bool {
				calls, open := h.toolCalls(sid)
				return calls >= 1 && len(open) == 0
			},
		},
	}

	rep := s5Report{Mode: "offline-fixture-model", RealModelVerified: false}
	for _, tk := range tasks {
		if tk.setup != nil {
			tk.setup()
		}
		sid := h.session(work).ID
		asked := h.countEvents(sid, proto.EventApprovalRequest)
		start := time.Now()
		for _, p := range tk.prompts {
			h.turn(sid, p)
		}
		passed := tk.check(sid)
		res := s5Task{Name: tk.name, Kind: tk.kind, Passed: passed, FirstTry: passed}
		res.DurationMs = float64(time.Since(start).Microseconds()) / 1000
		res.Interventions = h.countEvents(sid, proto.EventApprovalRequest) - asked
		res.ToolCalls, _ = h.toolCalls(sid)
		res.InputTokens, res.OutputTokens = usage(sid)
		if !passed {
			res.Error = "independent check failed"
			t.Errorf("task %s failed its independent check", tk.name)
		}
		// The fixture spends 1200 input and 34 output tokens a model call:
		// no tokens means the turn's usage was lost on the way to Versta.
		if res.InputTokens%1200 != 0 || res.InputTokens == 0 || res.OutputTokens != res.InputTokens/1200*34 {
			t.Errorf("task %s: usage %d/%d is not whole fixture calls", tk.name, res.InputTokens, res.OutputTokens)
		}
		rep.Tasks = append(rep.Tasks, res)
	}

	pid := h.srv.AgentPID()
	rep.OgmaRSSMiB = rssMiB(pid)
	time.Sleep(1500 * time.Millisecond)
	rep.OgmaRSSSettledMiB = rssMiB(pid)
	n, first := 0, 0
	for _, r := range rep.Tasks {
		if r.Passed {
			n++
		}
		if r.FirstTry {
			first++
		}
		rep.Interventions += r.Interventions
		rep.ToolCalls += r.ToolCalls
		rep.Tokens += r.InputTokens + r.OutputTokens
		rep.DurationMs += r.DurationMs
	}
	rep.PassRate = float64(n) / float64(len(rep.Tasks))
	rep.FirstTryRate = float64(first) / float64(len(rep.Tasks))
	raw, _ := json.MarshalIndent(rep, "", "  ")
	t.Logf("S5 report:\n%s", raw)
	if path := os.Getenv("S5_REPORT"); path != "" {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
