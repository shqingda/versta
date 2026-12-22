package ogma_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// lastingCodex is a Codex app-server that writes down who asked it for what.
// Like the real one it keeps its threads for the next process, but not what
// the process itself remembers.
const lastingCodex = `#!/usr/bin/env node
const fs=require("fs"), home=process.env.CODEX_HOME, log=home+"/log"
const send=o=>console.log(JSON.stringify(o)), T="thread-1"
const tell=(method,params)=>send({method,params:{threadId:T,...params}})
fs.appendFileSync(log,JSON.stringify({pid:process.pid,method:"(start)",args:process.argv.slice(2),flag:process.env.FLAG})+"\n")
const account=fs.readFileSync(home+"/auth.json","utf8") // as of its start
let plugins=false,n=0,goal=null,asks={},left=0,open=null,q=0
const level=(...l)=>l.map(reasoningEffort=>({reasoningEffort}))
const models=[
 {id:"big",model:"big",displayName:"Big",isDefault:true,defaultReasoningEffort:"low",supportedReasoningEfforts:level("low","medium","high")},
 {id:"small",model:"small",displayName:"Small",defaultReasoningEffort:"tiny",supportedReasoningEfforts:level("tiny","huge")},
 {id:"plain",model:"plain",displayName:"Plain",supportedReasoningEfforts:[]}]
const ask=(method,params)=>new Promise(ok=>{const id="ask"+ ++q;asks[id]=ok;send({id,method,params})})
const start=()=>{open="turn"+ ++n;tell("turn/started",{turn:{id:open}});return open}
const say=text=>tell("item/completed",{item:{type:"agentMessage",id:"m"+n+Math.random(),text}})
const end=(status="completed")=>{const id=open;open=null;tell("turn/completed",{turn:{id,status}})}
const chase=()=>{ // the goal's next turns
 if(!goal||goal.status!=="active")return
 if(left--<=0){goal.status="complete";tell("thread/goal/updated",{goal});return}
 start();say("more "+left);end();setTimeout(chase,30)
}
async function run(text){
 if(text==="ask"){
  let r=await ask("item/commandExecution/requestApproval",{threadId:"child",itemId:"c",command:"make"}); say("child "+r.result.decision)
  r=await ask("item/tool/requestUserInput",{threadId:T,itemId:"i",questions:[{id:"q1",question:"Color?",options:[{label:"red"},{label:"blue"}]}]}); say("color "+JSON.stringify(r.result.answers))
  r=await ask("item/permissions/requestApproval",{threadId:T,itemId:"p",permissions:{fileSystem:{write:["/x"]}}}); say("permissions "+JSON.stringify(r.result.permissions))
  r=await ask("mcpServer/elicitation/request",{threadId:T,serverName:"mail",mode:"form",message:"Send?",requestedSchema:{type:"object",properties:{count:{type:"integer",title:"Count"}},required:["count"]}}); say("form "+JSON.stringify(r.result))
  r=await ask("something/new",{}); say("new "+r.error.code)
 }
 if(text==="hang")return
 if(text==="plugins"){say("plugins "+plugins);end();return}
 if(text==="late"){say("now");end();setTimeout(()=>{start();say("came by itself");end()},300);return}
 say("answer "+text);end()
 if(goal){left=2;setTimeout(chase,30)}
}
require("readline").createInterface({input:process.stdin}).on("line",line=>{
 const r=JSON.parse(line), p=r.params||{}
 if(r.id!==undefined&&!r.method){asks[r.id](r);return}
 fs.appendFileSync(log,JSON.stringify({pid:process.pid,method:r.method,params:p})+"\n")
 if(r.id===undefined)return
 const ok=result=>send({id:r.id,result})
 switch(r.method){
 case "initialize": return ok({})
 case "plugin/installed": return void setTimeout(()=>{plugins=true;ok({marketplaces:[]})},200)
 case "model/list": return ok({data:models})
 case "config/read": return ok({config:{model:"big",model_reasoning_effort:"medium",sandbox_workspace_write:{writable_roots:["/extra"],network_access:true}}})
 case "account/read": return ok({account:{email:account}})
 case "thread/start": case "thread/resume": return ok({thread:{id:T},model:p.model||"big",reasoningEffort:"medium"})
 case "thread/fork": return ok({thread:{id:"copy"}})
 case "thread/backgroundTerminals/list": return ok({data:[]})
 case "thread/goal/get": return ok({goal})
 case "thread/goal/set": goal={...goal,...p};return ok({goal})
 case "turn/start": { const id=start(); ok({turn:{id}}); return void run(p.input[0].text) }
 case "turn/interrupt": ok({}); return end("interrupted")
 }
 send({id:r.id,error:{code:-32601,message:"no such method"}})
})
process.stdin.on("end",()=>process.exit(0))
`

type codexCall struct {
	PID    int
	Method string
	Args   []string
	Flag   string
	Params map[string]any
}

type codexFake struct {
	*rpcHarness
	sid, home string
}

func lastingCodexSession(t *testing.T) *codexFake {
	t.Helper()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte("ada"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, sess := externalSession(t, "codex", lastingCodex)
	var set proto.Settings
	h.call(proto.MethodSettings, nil, &set)
	set.External[0].Env = []string{"CODEX_HOME=" + home, "FLAG=yes"}
	set.External[0].Args = []string{"-c", "x=1"}
	h.call(proto.MethodSetSettings, set, nil)
	return &codexFake{h, sess.ID, home}
}

func (f *codexFake) calls(method string) (out []codexCall) {
	f.t.Helper()
	for _, line := range strings.Split(strings.TrimSpace(mustRead(f.t, filepath.Join(f.home, "log"))), "\n") {
		var c codexCall
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			f.t.Fatal(err)
		}
		if c.Method == method {
			out = append(out, c)
		}
	}
	return out
}

// say runs a turn to its end and gives the last turn/start.
func (f *codexFake) say(text string) codexCall {
	f.t.Helper()
	ended := f.countEvents(f.sid, proto.EventTurnEnd)
	waitUntil(f.t, 10*time.Second, "the prompt to be taken", func() bool {
		_, failed := f.try(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: text}, nil)
		return failed == nil
	})
	waitUntil(f.t, 20*time.Second, "the end of "+text, func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) > ended })
	starts := f.calls("turn/start")
	return starts[len(starts)-1]
}

func (f *codexFake) set(p proto.SessionUpdate) {
	f.t.Helper()
	p.SessionID = f.sid
	f.call(proto.MethodSessionUpdate, p, nil)
}

func (f *codexFake) session() (model, effort string) {
	f.t.Helper()
	x, err := f.st.GetSession(f.t.Context(), f.sid)
	if err != nil {
		f.t.Fatal(err)
	}
	return x.Model, x.Effort
}

func ptr[T any](v T) *T { return &v }

// Codex loads its plugins after the handshake; the first turn waits for them,
// or it goes without their skills. Later turns have them already.
func TestCodexFirstTurnHasPlugins(t *testing.T) {
	f := lastingCodexSession(t)
	f.say("plugins")
	if log := logOf(t, f.rpcHarness, f.sid); !strings.Contains(log, "plugins true") {
		t.Errorf("the first turn started before the plugins were there:\n%s", log)
	}
	f.say("two")
	if n := len(f.calls("plugin/installed")); n != 1 {
		t.Errorf("asked for the plugins %d times", n)
	}
}

// The app-server lasts from turn to turn, started as the user set it up, and
// takes a changed permission, model or effort with the next turn.
func TestCodexKeepsItsProcess(t *testing.T) {
	f := lastingCodexSession(t)
	first := f.say("one")
	if first.Params["model"] != nil || first.Params["effort"] != nil {
		t.Errorf("the first turn overrides what Codex picked: %v", first.Params)
	}
	// The user's config.toml says medium, though the model's own default is low.
	if m, e := f.session(); m != "big" || e != "medium" {
		t.Errorf("the session shows %q %q", m, e)
	}
	second := f.say("two")
	f.set(proto.SessionUpdate{Mode: ptr("auto"), Model: ptr("small"), Effort: ptr("high")})
	third := f.say("three")
	if first.PID != second.PID || second.PID != third.PID || len(f.calls("thread/resume")) != 0 {
		t.Errorf("another process for a later turn: %d %d %d", first.PID, second.PID, third.PID)
	}
	if second.Params["sandboxPolicy"] != nil {
		t.Errorf("unchanged permissions sent again: %v", second.Params)
	}
	// high is none of small's levels: its own default goes in its place.
	if third.Params["model"] != "small" || third.Params["effort"] != "tiny" {
		t.Errorf("model and effort: %v", third.Params)
	}
	if m, e := f.session(); m != "small" || e != "tiny" {
		t.Errorf("the session shows %q %q", m, e)
	}
	if s, _ := json.Marshal(third.Params["sandboxPolicy"]); !strings.Contains(string(s), `"workspaceWrite"`) || !strings.Contains(string(s), `"/extra"`) {
		t.Errorf("sandbox: %s", s)
	}
	f.set(proto.SessionUpdate{Model: ptr("plain"), Effort: ptr("")})
	if last := f.say("four"); last.Params["model"] != "plain" || last.Params["effort"] != nil {
		t.Errorf("an effort for a model without: %v", last.Params)
	}
	start := f.calls("(start)")[0]
	if !slices.Equal(start.Args, []string{"-c", "x=1", "app-server"}) || start.Flag != "yes" {
		t.Errorf("started as %+v", start)
	}
}

// Another account or other settings of Codex's own need another process; a
// sign-in renewed for the same account does not.
func TestCodexRestartsForAnotherAccount(t *testing.T) {
	f := lastingCodexSession(t)
	touch := func(name, text string) {
		t.Helper()
		p := filepath.Join(f.home, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		later := time.Now().Add(time.Duration(len(f.calls("turn/start"))) * time.Hour)
		if err := os.Chtimes(p, later, later); err != nil {
			t.Fatal(err)
		}
	}
	one := f.say("one")
	touch("auth.json", "ada")
	if two := f.say("two"); two.PID != one.PID {
		t.Error("a renewed sign-in ended the process")
	}
	touch("auth.json", "bob")
	three := f.say("three")
	if three.PID == one.PID {
		t.Error("bob goes on in ada's process")
	}
	touch("config.toml", "[mcp_servers.x]")
	if four := f.say("four"); four.PID == three.PID {
		t.Error("the new settings are not read")
	}
	if n := len(f.calls("thread/resume")); n != 2 {
		t.Errorf("%d resumes, want 2", n)
	}
}

// What Codex asks reaches the user, a sub-agent's questions too.
func TestCodexAsks(t *testing.T) {
	f := lastingCodexSession(t)
	f.call(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: "ask"}, nil)
	for i, ans := range []proto.ApprovalAnswer{{Allow: true}, {Allow: true, Text: "blue"}, {Allow: true}, {Allow: true, Text: "3"}} {
		waitUntil(t, 10*time.Second, fmt.Sprint("request ", i), func() bool { return f.countEvents(f.sid, proto.EventApprovalRequest) == i+1 })
		e, _ := f.lastEvent(f.sid, proto.EventApprovalRequest)
		var a proto.Approval
		_ = json.Unmarshal(e.Data, &a)
		ans.SessionID, ans.ApprovalID = f.sid, a.ID
		f.call(proto.MethodApprovalRespond, ans, nil)
	}
	waitUntil(t, 10*time.Second, "the end", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) == 1 })
	got := logOf(t, f.rpcHarness, f.sid)
	for _, want := range []string{"child accept", `color {"q1":{"answers":["blue"]}}`, `permissions {"fileSystem":{"write":["/x"]}}`, `form {"action":"accept","content":{"count":3}}`, "new -32601"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

// Goal mode sets Codex's own goal. The turns Codex starts for it are one turn
// here, and a stop leaves the goal paused.
func TestCodexGoal(t *testing.T) {
	f := lastingCodexSession(t)
	f.set(proto.SessionUpdate{Agent: ptr(proto.AgentGoal)})
	f.say("build it")
	sets := f.calls("thread/goal/set")
	if len(sets) != 1 || sets[0].Params["threadId"] != "thread-1" || sets[0].Params["objective"] != "build it" {
		t.Fatalf("goal: %+v", sets)
	}
	log := logOf(t, f.rpcHarness, f.sid)
	if !strings.Contains(log, "more 0") || f.countEvents(f.sid, proto.EventTurnEnd) != 1 {
		t.Errorf("the goal's turns are not one:\n%s", log)
	}
	ended := f.countEvents(f.sid, proto.EventTurnEnd)
	waitUntil(t, 10*time.Second, "hang", func() bool {
		_, failed := f.try(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: "hang"}, nil)
		return failed == nil
	})
	f.call(proto.MethodCancel, proto.SessionRef{SessionID: f.sid}, nil)
	waitUntil(t, 10*time.Second, "the stop", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) > ended })
	if end := lastTurnEnd(t, f.rpcHarness, f.sid); !end.Stopped {
		t.Errorf("ended %+v", end)
	}
	sets = f.calls("thread/goal/set")
	if last := sets[len(sets)-1]; last.Params["status"] != "paused" {
		t.Errorf("the goal goes on after a stop: %+v", last)
	}
	if again := f.say("after"); again.PID != f.calls("turn/start")[0].PID {
		t.Error("a stop ended the process")
	}
}

// A turn Codex starts by itself shows as one.
func TestCodexTurnByItself(t *testing.T) {
	f := lastingCodexSession(t)
	f.say("late")
	waitUntil(t, 10*time.Second, "Codex's own turn", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) == 2 })
	if log := logOf(t, f.rpcHarness, f.sid); !strings.Contains(log, "came by itself") {
		t.Errorf("not shown:\n%s", log)
	}
}

// A fork is Codex's own copy of the thread, with all that the thread has.
func TestCodexForksItsThread(t *testing.T) {
	f := lastingCodexSession(t)
	f.say("one")
	var fork proto.Session
	f.call(proto.MethodSessionFork, proto.SessionRef{SessionID: f.sid}, &fork)
	x, err := f.st.GetSession(t.Context(), fork.ID)
	if err != nil || x.RemoteID != "copy" {
		t.Errorf("fork has thread %q, %v", x.RemoteID, err)
	}
}
