package ogma_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/ogma"
	"github.com/shqingda/versta/proto"
)

// externalSession is a session of a fake external agent; none of these tests
// start Ogma.
func externalSession(t *testing.T, engine, script string) (*rpcHarness, proto.Session) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agent-fake")
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	h := harnessAt(t, work, []string{"/usr/bin/false"}, t.TempDir(), filepath.Join(t.TempDir(), "x.db"))
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: engine, Enabled: true, Path: path}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: engine}, &sess)
	return h, sess
}

func say(t *testing.T, h *rpcHarness, sid string, role proto.Role, text string) {
	t.Helper()
	if _, err := h.st.Append(t.Context(), sid, proto.EventMessage, proto.Text(role, text)); err != nil {
		t.Fatal(err)
	}
}

// An agent that no longer has the session goes on in a new one, told what was
// said before; one that is only signed out keeps it.
func TestExternalSessionLost(t *testing.T) {
	const acp = `#!/usr/bin/env node
const fs=require("fs"),v=VERSION
const send=o=>console.log(JSON.stringify({jsonrpc:"2.0",...o}))
require("readline").createInterface({input:process.stdin}).on("line",l=>{
 const r=JSON.parse(l)
 if(r.method==="initialize")send({id:r.id,result:{protocolVersion:v,info:{name:"fake",version:"1"},capabilities:{}}})
 else if(r.method==="session/resume")send({id:r.id,error:ERROR})
 else if(r.method==="session/new")send({id:r.id,result:{sessionId:"new"}})
 else if(r.method==="session/prompt"){
  fs.writeFileSync(process.argv[1]+".prompt",JSON.stringify(r.params.prompt))
  const up=update=>send({method:"session/update",params:{sessionId:"new",update}})
  up({sessionUpdate:"agent_message_chunk",messageId:"m",content:{type:"text",text:"hi"}})
  send({id:r.id,result:v===1?{stopReason:"end_turn"}:{}})
  if(v===2){up({sessionUpdate:"state_update",state:"running"});up({sessionUpdate:"state_update",state:"idle",stopReason:"end_turn"})}
 }
})
`
	const claude = `#!/usr/bin/env node
const fs=require("fs")
if(process.argv.includes("--resume")){FAIL}
const lines=[]
require("readline").createInterface({input:process.stdin}).on("line",l=>{
lines.push(l)
if(lines.length<2)return
fs.writeFileSync(process.argv[1]+".prompt",l)
console.log(JSON.stringify({type:"system",subtype:"init",session_id:"new"}))
console.log(JSON.stringify({type:"assistant",session_id:"new",message:{content:[{type:"text",text:"hi"}]}}))
console.log(JSON.stringify({type:"result",subtype:"success",session_id:"new",result:"hi"}))
})
`
	gone := strings.NewReplacer("VERSION", "1", "ERROR", `{code:-32002,message:"Resource gone"}`)
	for _, tc := range []struct {
		name, engine, script string
		keeps                bool
	}{
		{"grok", "grok", gone.Replace(acp), false},
		{"opencode", "opencode", strings.NewReplacer("VERSION", "1", "ERROR", `{code:-32603,message:"Session not found"}`).Replace(acp), false},
		{"acp v2", "acp:fake", strings.NewReplacer("VERSION", "2", "ERROR", `{code:-32002,message:"Resource gone"}`).Replace(acp), false},
		{"signed out", "grok", strings.NewReplacer("VERSION", "1", "ERROR", `{code:-32000,message:"Authentication required"}`).Replace(acp), true},
		{"claude", "claude", strings.Replace(claude, "FAIL", `console.error("No conversation found with session ID: gone");process.exit(1)`, 1), false},
		{"claude result", "claude", strings.Replace(claude, "FAIL", `console.log(JSON.stringify({type:"result",subtype:"error_during_execution",is_error:true,session_id:"other",errors:["No conversation found with session ID: gone"]}));process.exit(1)`, 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, sess := externalSession(t, tc.engine, tc.script)
			say(t, h, sess.ID, proto.User, "remember 4711")
			if err := h.st.SetRemoteID(t.Context(), sess.ID, "gone"); err != nil {
				t.Fatal(err)
			}
			_, failed := h.try(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "go on"}, nil)
			if tc.keeps {
				x, _ := h.st.GetSession(t.Context(), sess.ID)
				if failed == nil || x.RemoteID != "gone" {
					t.Fatalf("err=%v remote=%q", failed, x.RemoteID)
				}
				return
			}
			if failed != nil {
				t.Fatal(failed)
			}
			waitUntil(t, 10*time.Second, "the end", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) == 1 })
			x, _ := h.st.GetSession(t.Context(), sess.ID)
			set := proto.Settings{}
			h.call(proto.MethodSettings, nil, &set)
			prompt, err := os.ReadFile(set.External[0].Path + ".prompt")
			if err != nil || x.RemoteID != "new" {
				t.Fatalf("remote=%q err=%v", x.RemoteID, err)
			}
			if s := string(prompt); strings.Count(s, "remember 4711") != 1 || strings.Count(s, "go on") != 1 {
				t.Errorf("prompt: %s", s)
			}
		})
	}
}

// What /compact, a fork and a rewind carry over is the end of the
// conversation, in whole characters.
func TestExternalKeepsLatest(t *testing.T) {
	h, sess := externalSession(t, "grok", "#!/bin/sh\nexit 1\n")
	const turns = 40
	for i := 1; i <= turns; i++ {
		if _, err := h.st.Append(t.Context(), sess.ID, proto.EventTurnStart, proto.TurnStart{Text: "q"}); err != nil {
			t.Fatal(err)
		}
		say(t, h, sess.ID, proto.User, fmt.Sprintf("问题%03d %s", i, strings.Repeat("中文内容", 400)))
		say(t, h, sess.ID, proto.Assistant, fmt.Sprintf("回答%03d %s", i, strings.Repeat("结论", 800)))
		if _, err := h.st.Append(t.Context(), sess.ID, proto.EventTurnEnd, proto.TurnEnd{}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, sid string, last, limit int) {
		t.Helper()
		b, err := h.st.Setting(t.Context(), store.HistorySeedKey(sid))
		seed := string(b)
		if err != nil || !utf8.ValidString(seed) || len(seed) > limit || len(seed) < limit*3/4 {
			t.Fatalf("%s: %d bytes, valid=%v, %v", what, len(seed), utf8.ValidString(seed), err)
		}
		if !strings.Contains(seed, fmt.Sprintf("回答%03d", last)) || strings.Contains(seed, fmt.Sprintf("问题%03d", last+1)) || strings.Contains(seed, "问题001") {
			t.Errorf("%s does not end with turn %d", what, last)
		}
	}
	var fork proto.Session
	h.call(proto.MethodSessionFork, proto.SessionRef{SessionID: sess.ID}, &fork)
	check("fork", fork.ID, turns, 201_000)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "/compact", Compact: true}, nil)
	check("compact", sess.ID, turns, 49_000)
	starts, err := h.st.Events(t.Context(), sess.ID, 0, 0, proto.EventTurnStart)
	if err != nil {
		t.Fatal(err)
	}
	h.call(proto.MethodRewind, proto.Rewind{SessionID: sess.ID, TurnSeq: starts[38].Seq, Action: "conversation"}, nil)
	check("rewind", sess.ID, 38, 201_000)
}

func TestOgmaDoesNotAnswer(t *testing.T) {
	work := t.TempDir()
	h := harnessAt(t, work, []string{"/bin/sh", "-c", "exec sleep 60"}, t.TempDir(), filepath.Join(t.TempDir(), "x.db"),
		func(o *ogma.Options) { o.StartTimeout = 300 * time.Millisecond })
	start := time.Now()
	if _, failed := h.try(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work}, nil); failed == nil || time.Since(start) > 10*time.Second {
		t.Fatalf("%v after %v", failed, time.Since(start))
	}
}

// A setting changed while the session moves to a worktree stays.
func TestSettingsChangedDuringMove(t *testing.T) {
	work := t.TempDir()
	run := func(args ...string) { gitIn(t, work, args...) }
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(work, "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", ".")
	run("commit", "-qm", "a")
	// The move takes until the test has changed the settings.
	hook := "#!/bin/sh\ntouch '" + work + "/moving'\nwhile [ ! -e '" + work + "/changed' ]; do sleep 0.05; done\n"
	if err := os.WriteFile(filepath.Join(work, ".git/hooks/post-checkout"), []byte(hook), 0o700); err != nil {
		t.Fatal(err)
	}
	h := startHarness(t, work)
	sess := h.session(work)
	full := "full"
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sess.ID, Mode: &full}, nil)
	moved := make(chan *proto.Error, 1)
	go func() {
		on := true
		_, err := h.try(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sess.ID, Worktree: &on}, nil)
		moved <- err
	}()
	waitUntil(t, 15*time.Second, "the move", func() bool { _, err := os.Stat(filepath.Join(work, "moving")); return err == nil })
	title, ask := "renamed by the user", "ask"
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sess.ID, Title: &title, Mode: &ask}, nil)
	if err := os.WriteFile(filepath.Join(work, "changed"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := <-moved; err != nil {
		t.Fatal(err)
	}
	x, err := h.st.GetSession(t.Context(), sess.ID)
	if err != nil || x.Title != title || x.Mode != ask || x.Cwd == work {
		t.Fatalf("%+v %v", x, err)
	}
	// Ogma goes by it too: the command is asked about.
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "run touch asked"}, nil)
	waitUntil(t, 10*time.Second, "the approval", func() bool { return h.countEvents(sess.ID, proto.EventApprovalRequest) == 1 })
	var ap proto.Approval
	e, _ := h.lastEvent(sess.ID, proto.EventApprovalRequest)
	_ = json.Unmarshal(e.Data, &ap)

	// A changed command runs as changed, whichever way it is allowed, and
	// leaves no rule behind.
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sess.ID, ApprovalID: ap.ID, Allow: true, Always: true, Forever: true, Command: "touch edited"}, nil)
	waitUntil(t, 10*time.Second, "the end", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) == 1 })
	if _, err := os.Stat(filepath.Join(x.Cwd, "edited")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(x.Cwd, "asked")); err == nil {
		t.Error("the command ran as asked")
	}
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "run touch asked"}, nil)
	waitUntil(t, 10*time.Second, "another approval", func() bool { return h.countEvents(sess.ID, proto.EventApprovalRequest) == 2 })
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sess.ID}, nil)
}
