package ogma_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

func workWith(t *testing.T, names ...string) string {
	t.Helper()
	work := t.TempDir()
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(work, n), []byte(n+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return work
}

// What each of several sub-agents does shows under the call that started it.
func TestParallelSubagents(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := workWith(t, "a.txt", "b.txt", "c.txt")
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	sess := h.session(work)
	h.turn(sess.ID, "parallel")
	steps := 0
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.events {
		var st proto.TaskStep
		if e.Type != proto.EventTaskStep || json.Unmarshal(e.Data, &st) != nil {
			continue
		}
		steps++
		if n, ok := strings.CutPrefix(st.CallID, "sub-"); !ok || !strings.Contains(string(st.Call.Args), n+".txt") {
			t.Errorf("%s shows under %q", st.Call.Args, st.CallID)
		}
	}
	if steps < 3 {
		t.Errorf("%d steps", steps)
	}
}

func TestTaskGraphStates(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := workWith(t, "a.txt", "b.txt")
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	sess := h.session(work)
	h.turn(sess.ID, "graph")
	var got []string
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.events {
		switch e.Type {
		case proto.EventTaskState:
			var st proto.TaskState
			_ = json.Unmarshal(e.Data, &st)
			got = append(got, st.Task+" "+st.State)
		case proto.EventTaskStep:
			var st proto.TaskStep
			_ = json.Unmarshal(e.Data, &st)
			if len(got) == 0 || got[len(got)-1] != st.Task+" "+st.Call.Name {
				got = append(got, st.Task+" "+st.Call.Name)
			}
		case proto.EventToolStart:
			var te proto.ToolEvent
			_ = json.Unmarshal(e.Data, &te)
			got = append(got, te.Call.Name)
		case proto.EventToolEnd:
			var te proto.ToolEvent
			_ = json.Unmarshal(e.Data, &te)
			t.Log(te.Result.Content)
		}
	}
	want := "run_tasks, one run, one read_file, one done, next run, next read_file, next done"
	if s := strings.Join(got, ", "); s != want {
		t.Errorf("got  %s\nwant %s", s, want)
	}
}

// Each question has its own answer, which need not be one of the choices.
func TestQuestionsOneByOne(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	sess := h.session(work)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "ask"}, nil)
	for i, want := range []proto.Approval{{Question: "Pick a color", Options: []string{"red", "blue"}}, {Question: "Your name?"}} {
		waitUntil(t, 20*time.Second, want.Question, func() bool { return h.countEvents(sess.ID, proto.EventApprovalRequest) == i+1 })
		e, _ := h.lastEvent(sess.ID, proto.EventApprovalRequest)
		var a proto.Approval
		_ = json.Unmarshal(e.Data, &a)
		if a.Question != want.Question || len(a.Options) != len(want.Options) {
			t.Fatalf("asked %+v", a)
		}
		h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sess.ID, ApprovalID: a.ID, Allow: true, Text: []string{"dark green", "Ada"}[i]}, nil)
	}
	waitUntil(t, 20*time.Second, "end", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) == 1 })
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.events {
		var te proto.ToolEvent
		if e.Type == proto.EventToolEnd && json.Unmarshal(e.Data, &te) == nil {
			if te.Result.IsError || !strings.Contains(te.Result.Content, "dark green") || !strings.Contains(te.Result.Content, "Ada") {
				t.Errorf("answers %+v", te.Result)
			}
		}
	}
}

// A fork taken while a turn runs is not itself running.
func TestForkWhileRunning(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	sess := h.session(work)
	h.turn(sess.ID, "hi")
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "slow"}, nil)
	waitUntil(t, 20*time.Second, "start", func() bool { return h.countEvents(sess.ID, proto.EventTextDelta) > 1 })
	var fork proto.Session
	h.call(proto.MethodSessionFork, proto.SessionRef{SessionID: sess.ID}, &fork)
	log, err := h.st.Events(t.Context(), fork.ID, 0, 0, proto.EventTurnStart, proto.EventTurnEnd)
	if err != nil || len(log) != 4 || log[3].Type != proto.EventTurnEnd {
		t.Fatalf("%v %+v", err, log)
	}
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sess.ID}, nil)
	h.turn(fork.ID, "again")
}

func TestSecondSideQuestionCancelled(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	sess := h.session(work)
	h.turn(sess.ID, "hi")
	ended := make(chan string, 2)
	for _, q := range []string{"first", "second"} {
		go func() {
			h.try(proto.MethodSideAsk, proto.SideAsk{SessionID: sess.ID, Text: "slow", QuestionID: q}, nil)
			ended <- q
		}()
		time.Sleep(500 * time.Millisecond)
	}
	if q := <-ended; q != "first" {
		t.Fatalf("%s ended first", q)
	}
	h.call(proto.MethodSideCancel, proto.SideCancel{SessionID: sess.ID}, nil)
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the second question goes on")
	}
}

// A folder that is gone fails the prompt instead of a turn that can do
// nothing in it.
func TestPromptWithoutFolder(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	h := harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "x.db"))
	sess := h.session(work)
	h.turn(sess.ID, "hi")
	if err := os.RemoveAll(work); err != nil {
		t.Fatal(err)
	}
	if _, fail := h.try(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "again"}, nil); fail == nil || fail.Code != "not_found" {
		t.Fatalf("%+v", fail)
	}
	if n := h.countEvents(sess.ID, proto.EventTurnStart); n != 1 {
		t.Fatalf("%d turns started", n)
	}
}

// Ogma exiting as it is handed a waiting prompt leaves that prompt in view.
func TestCrashKeepsQueued(t *testing.T) {
	cmd, home := ogmaFixtureEnv(t)
	work := t.TempDir()
	proxy := filepath.Join(t.TempDir(), "proxy.mjs")
	script := `import{spawn}from"child_process";import{createInterface}from"readline"
const c=spawn(process.argv[2],process.argv.slice(3),{stdio:["pipe","inherit","inherit"]})
let n=0
createInterface({input:process.stdin}).on("line",l=>{
 if(JSON.parse(l).method==="session/prompt"&&++n===2){c.kill("SIGKILL");process.exit(1)}
 c.stdin.write(l+"\n")
}).on("close",()=>c.stdin.end())
c.on("exit",code=>process.exit(code??1))
`
	if err := os.WriteFile(proxy, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	h := harnessAt(t, work, append([]string{"node", proxy}, cmd...), home, filepath.Join(t.TempDir(), "x.db"))
	sess := h.session(work)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "run sleep 1"}, nil)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "waits"}, nil)
	waitUntil(t, 30*time.Second, "first ends or asks", func() bool {
		return h.countEvents(sess.ID, proto.EventTurnEnd) > 0 || h.countEvents(sess.ID, proto.EventApprovalRequest) > 0
	})
	if h.countEvents(sess.ID, proto.EventTurnEnd) == 0 {
		a := h.asked(sess.ID)
		h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sess.ID, ApprovalID: a.ID, Allow: true}, nil)
	}
	waitUntil(t, 20*time.Second, "both turns end", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) == 2 })
	var q proto.Queue
	waitUntil(t, 5*time.Second, "the prompt waits again", func() bool {
		e, _ := h.lastEvent(sess.ID, proto.EventQueue)
		return json.Unmarshal(e.Data, &q) == nil && len(q.Items) == 1 && q.Items[0].Text == "waits" && q.Items[0].Paused
	})
	time.Sleep(200 * time.Millisecond)
	if e, _ := h.lastEvent(sess.ID, proto.EventQueue); json.Unmarshal(e.Data, &q) != nil || len(q.Items) != 1 {
		t.Fatalf("queue %s", e.Data)
	}
}
