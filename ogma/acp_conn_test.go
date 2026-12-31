package ogma_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

const lastingACP = `#!/usr/bin/env node
const fs=require("fs"), log=process.env.CODEX_HOME+"/log"
const note=o=>fs.appendFileSync(log,JSON.stringify({pid:process.pid,...o})+"\n")
note({method:"(start)",args:process.argv.slice(2)})
if(process.argv[2]==="models"){console.log("lab/a\nlab/b\nlab/a\nignored output\n");process.exit(0)}
const caps=process.env.TEST_LOAD_ONLY?{loadSession:true}:{sessionCapabilities:{resume:{},delete:{}}}
const send=o=>console.log(JSON.stringify({jsonrpc:"2.0",...o})), up=update=>send({method:"session/update",params:{sessionId:"s",update}})
const say=text=>up({sessionUpdate:"agent_message_chunk",content:{type:"text",text}})
let model="lab/a",effort="default",mode="build",hang,asked
const levels=()=>model==="lab/a"?["low","high","default"]:model==="lab/b"?["tiny"]:[]
const pick=l=>l.map(value=>({value,name:value.toUpperCase()}))
const state=()=>({configOptions:[
 {id:"model",category:"model",currentValue:model,options:pick(["lab/a","lab/b","lab/c"])},
 ...(levels().length?[{id:"effort",category:"thought_level",currentValue:levels().includes(effort)?effort:levels()[0],options:pick(levels())}]:[]),
 {id:"mode",category:"mode",currentValue:mode,options:pick(["build","plan"])}]})
require("readline").createInterface({input:process.stdin}).on("line",async l=>{
 const r=JSON.parse(l), p=r.params||{}
 if(!r.method)return asked(r)
 note({method:r.method,params:p})
 const ok=result=>send({id:r.id,result})
 switch(r.method){
 case "initialize": return ok({protocolVersion:1,agentCapabilities:caps})
 case "session/new": return ok({sessionId:"s",...state()})
 case "session/load": say("historical replay");return ok(state())
 case "session/resume": case "session/delete": return ok(state())
 case "session/set_config_option":
  if(p.configId==="model")model=p.value
  if(p.configId==="effort")effort=p.value
  if(p.configId==="mode")mode=p.value
  return ok(state())
 case "session/cancel": return hang({stopReason:"cancelled"})
 case "session/prompt": {
  const text=p.prompt[0].text
  note({method:"ran",params:{model,effort,mode,text}})
  if(text==="hang"){say("working");hang=ok;return}
  if(text==="odd"){const a=await new Promise(done=>{asked=done;send({id:"x",method:"fs/read_text_file",params:{}})});say("odd "+a.error.code)}
  if(text.startsWith("holds ")){const [used,size]=text.slice(6).split(" ").map(Number);send({method:"session/update",params:{sessionId:"s",update:{sessionUpdate:"usage_update",used,size}}})}
  if(text.startsWith("total "))send({method:"session/update",params:{sessionId:"s",_meta:{totalTokens:+text.slice(6)},update:{sessionUpdate:"tool_call_update",toolCallId:"none"}}})
  say("answer");return ok({stopReason:"end_turn"})}
 }
 send({id:r.id,error:{code:-32601,message:"no such method"}})
})
process.stdin.on("end",()=>process.exit(0))
`

func lastingFake(t *testing.T, engine, script string) *codexFake {
	t.Helper()
	home := t.TempDir()
	h, sess := externalSession(t, engine, script)
	var set proto.Settings
	h.call(proto.MethodSettings, nil, &set)
	set.External[0].Env = []string{"CODEX_HOME=" + home}
	h.call(proto.MethodSetSettings, set, nil)
	return &codexFake{h, sess.ID, home}
}

// ask runs a turn that the agent has to be ready for.
func (f *codexFake) ask(text string) {
	f.t.Helper()
	ended := f.countEvents(f.sid, proto.EventTurnEnd)
	deltas := f.countEvents(f.sid, proto.EventTextDelta)
	waitUntil(f.t, 10*time.Second, "the prompt to be taken", func() bool {
		_, failed := f.try(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: text}, nil)
		return failed == nil
	})
	if text == "hang" {
		waitUntil(f.t, 10*time.Second, "the current turn to stream", func() bool { return f.countEvents(f.sid, proto.EventTextDelta) > deltas })
		f.call(proto.MethodCancel, proto.SessionRef{SessionID: f.sid}, nil)
	}
	waitUntil(f.t, 20*time.Second, "the end of "+text, func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) > ended })
	end := lastTurnEnd(f.t, f.rpcHarness, f.sid)
	if end.Error != "" || end.Stopped != (text == "hang") {
		f.t.Fatalf("%s ended %+v", text, end)
	}
}

// An ACP agent lasts from turn to turn. What it is told to run with, and what
// the session then shows, are the same.
func TestACPKeepsItsProcess(t *testing.T) {
	for _, engine := range []string{"opencode", "acp:lab"} {
		t.Run(engine, func(t *testing.T) {
			f := lastingFake(t, engine, lastingACP)
			ran := func() string {
				all := f.calls("ran")
				p := all[len(all)-1].Params
				return fmt.Sprint(p["model"], " ", p["effort"], " ", p["mode"], " ", p["text"])
			}
			f.ask("one")
			if m, e := f.session(); m != "lab/a" || e != "default" {
				t.Errorf("the session shows %q %q", m, e)
			}
			f.set(proto.SessionUpdate{Effort: ptr("high"), Agent: ptr(proto.AgentPlan)})
			if f.ask("two"); ran() != "lab/a high plan two" {
				t.Errorf("ran %q", ran())
			}
			f.ask("hang")
			// high is none of b's levels: the agent keeps its own.
			f.set(proto.SessionUpdate{Model: ptr("lab/b"), Agent: ptr("")})
			if f.ask("odd"); !strings.HasPrefix(ran(), "lab/b high build") {
				t.Errorf("ran %q", ran())
			}
			if m, e := f.session(); m != "lab/b" || e != "tiny" {
				t.Errorf("the session shows %q %q", m, e)
			}
			if log := logOf(t, f.rpcHarness, f.sid); !strings.Contains(log, "odd -32601") {
				t.Errorf("an unknown request went unanswered:\n%s", log)
			}
			f.set(proto.SessionUpdate{Model: ptr("lab/c")})
			f.ask("last")
			if m, e := f.session(); m != "lab/c" || e != "" {
				t.Errorf("the session shows %q %q", m, e)
			}
			pids := map[int]bool{}
			for _, c := range f.calls("session/prompt") {
				pids[c.PID] = true
			}
			if len(pids) != 1 || len(f.calls("session/new")) != 1 {
				t.Errorf("%d processes, %d sessions", len(pids), len(f.calls("session/new")))
			}
			if n := len(f.calls("session/set_config_option")); n != 5 {
				t.Errorf("%d settings sent, want the 5 that changed", n)
			}
		})
	}
}

// Changing launch arguments forces a new process. A load can replay a transcript
// before the next prompt. That replay belongs neither on screen nor in the log.
func TestACPResumeAfterRestart(t *testing.T) {
	for _, tc := range []struct{ engine, method string }{
		{"opencode", "session/resume"}, {"opencode", "session/load"}, {"grok", "session/resume"},
	} {
		t.Run(tc.engine+"/"+tc.method, func(t *testing.T) {
			f := lastingFake(t, tc.engine, lastingACP)
			f.ask("original")
			var set proto.Settings
			f.call(proto.MethodSettings, nil, &set)
			set.External[0].Args = []string{"--offline", "acp"}
			if tc.method == "session/load" {
				set.External[0].Env = append(set.External[0].Env, "TEST_LOAD_ONLY=1")
			}
			f.call(proto.MethodSetSettings, set, nil)
			f.set(proto.SessionUpdate{Model: ptr("lab/b"), Effort: ptr("tiny")})
			f.ask("hang")
			f.ask("continued")
			resumes, cancels := f.calls(tc.method), f.calls("session/cancel")
			if len(f.calls("session/new")) != 1 || len(resumes) != 1 || len(cancels) != 1 ||
				resumes[0].Params["sessionId"] != "s" || cancels[0].Params["sessionId"] != "s" {
				t.Fatalf("unexpected reconnect %+v or stop %+v", resumes, cancels)
			}
			ran := f.calls("ran")
			if len(ran) != 3 || ran[0].PID == ran[1].PID || ran[1].PID != ran[2].PID ||
				ran[1].PID != cancels[0].PID || ran[1].PID != resumes[0].PID ||
				ran[2].Params["model"] != "lab/b" || ran[2].Params["text"] != "continued" {
				t.Fatalf("unexpected prompts after reconnect: %+v", ran)
			}
			if log := logOf(t, f.rpcHarness, f.sid); strings.Contains(log, "historical replay") {
				t.Fatalf("a resumed session replayed its history: %s", log)
			}
			if tc.engine == "opencode" {
				starts := f.calls("(start)")
				if len(starts) != 2 || !slices.Equal(starts[0].Args, []string{"acp"}) ||
					!slices.Equal(starts[1].Args, []string{"--offline", "acp"}) {
					t.Errorf("unexpected launch arguments: %+v", starts)
				}
			}
		})
	}
}

func TestOpenCodeCatalogFallback(t *testing.T) {
	f := lastingFake(t, "opencode", lastingACP)
	var set proto.Settings
	f.call(proto.MethodSettings, nil, &set)
	set.External[0].Env = append(set.External[0].Env, "TEST_LOAD_ONLY=1")
	f.call(proto.MethodSetSettings, set, nil)
	for range 2 {
		var models []proto.Model
		f.call(proto.MethodModels, proto.ModelsQuery{Account: "engine:opencode"}, &models)
		if len(models) != 2 || models[0].ID != "lab/a" || models[1].ID != "lab/b" {
			t.Fatalf("unexpected catalog: %+v", models)
		}
	}
	starts := f.calls("(start)")
	if len(starts) != 2 || !slices.Equal(starts[0].Args, []string{"acp"}) ||
		!slices.Equal(starts[1].Args, []string{"models"}) || len(f.calls("session/new")) != 0 {
		t.Errorf("catalog should be cached and never create an undeletable session: %+v", starts)
	}
}

// The levels of a model come from the agent, asked in a session of its own
// that is deleted again.
func TestACPCatalog(t *testing.T) {
	f := lastingFake(t, "acp:lab", lastingACP)
	read := func(model string) (out []proto.Model) {
		f.call(proto.MethodModels, proto.ModelsQuery{Account: "engine:acp:lab", Model: model}, &out)
		return out
	}
	all := read("")
	if len(all) != 3 || !all[0].Default || all[0].Name != "LAB/A" || !slices.Equal(all[0].Efforts, []string{"default", "low", "high"}) || all[0].DefaultEffort != "default" || all[1].Efforts != nil {
		t.Errorf("models: %+v", all)
	}
	if b := read("lab/b"); len(b) != 1 || !slices.Equal(b[0].Efforts, []string{"tiny"}) || b[0].DefaultEffort != "tiny" {
		t.Errorf("b: %+v", b)
	}
	read("lab/b")
	if c := read("lab/c"); len(c) != 1 || c[0].Efforts != nil {
		t.Errorf("c: %+v", c)
	}
	if n, d := len(f.calls("session/new")), len(f.calls("session/delete")); n != 3 || d != 3 {
		t.Errorf("%d sessions made, %d deleted; want 3", n, d)
	}
}

const lastingClaude = `#!/usr/bin/env node
const fs=require("fs"), log=process.env.CODEX_HOME+"/log"
const note=o=>fs.appendFileSync(log,JSON.stringify({pid:process.pid,...o})+"\n")
note({method:"(start)",args:process.argv.slice(2)})
const say=o=>console.log(JSON.stringify({session_id:"s",...o}))
const said=text=>say({type:"assistant",message:{content:[{type:"text",text}]}}), done=o=>say({type:"result",subtype:"success",...o})
require("readline").createInterface({input:process.stdin}).on("line",l=>{
 const m=JSON.parse(l)
 if(m.type==="control_request"&&m.request.subtype==="interrupt"){note({method:"interrupt"});return done({subtype:"error_during_execution",is_error:true})}
 if(m.type!=="user")return
 const text=m.message.content[0].text
 note({method:"user",params:{text}})
 say({type:"system",subtype:"init"})
 if(text==="hang")return said("working")
 said("answer "+text);done()
 if(text==="background")setTimeout(()=>{say({type:"system",subtype:"init"});said("the build is done");done()},300)
})
process.stdin.on("end",()=>process.exit(0))
`

func TestClaudeKeepsItsProcess(t *testing.T) {
	f := lastingFake(t, "claude", lastingClaude)
	f.ask("one")
	f.ask("hang")
	f.ask("background")
	ended := f.countEvents(f.sid, proto.EventTurnEnd)
	waitUntil(t, 10*time.Second, "Claude Code's own turn", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) > ended })
	if log := logOf(t, f.rpcHarness, f.sid); !strings.Contains(log, "the build is done") {
		t.Errorf("its own turn is not shown:\n%s", log)
	}
	if n := len(f.calls("(start)")); n != 1 || len(f.calls("interrupt")) != 1 {
		t.Errorf("%d processes", n)
	}
	f.set(proto.SessionUpdate{Mode: ptr("full")})
	f.ask("two")
	starts := f.calls("(start)")
	if last := starts[len(starts)-1].Args; len(starts) != 2 || !slices.Contains(last, "bypassPermissions") || !slices.Contains(last, "--resume") {
		t.Errorf("another mode: %v", last)
	}
}

// The context an agent says it holds is what shows, also after it compacted
// by itself; Versta's own count of all that was said only stands in for it.
func TestACPContextIsWhatTheAgentSays(t *testing.T) {
	f := lastingFake(t, "acp:lab", lastingACP)
	holds := func() (u proto.ContextUsage) {
		f.call(proto.MethodContextUsage, proto.SessionRef{SessionID: f.sid}, &u)
		return u
	}
	f.ask("one")
	if u := holds(); u.Used == 0 || u.Window != 200_000 {
		t.Errorf("counted %+v", u)
	}
	f.ask("holds 90000 100000")
	if u := holds(); u.Used != 90_000 || u.Window != 100_000 {
		t.Errorf("said %+v", u)
	}
	f.ask("total 12000")
	if u := holds(); u.Used != 12_000 {
		t.Errorf("after its own compaction %+v", u)
	}
	if n := f.countEvents(f.sid, proto.EventAgentCompacted); n != 1 {
		t.Errorf("told %d times of its own compaction", n)
	}
	f.ask("quiet") // says nothing of it: the last word stands
	if u := holds(); u.Used != 12_000 {
		t.Errorf("a quiet turn %+v", u)
	}
}
