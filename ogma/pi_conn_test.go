package ogma_test

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

const lastingPi = `#!/usr/bin/env node
const fs=require("fs"), dir=process.env.PI_CODING_AGENT_DIR, args=process.argv.slice(2)
const note=o=>fs.appendFileSync(dir+"/log",JSON.stringify({pid:process.pid,...o})+"\n")
note({method:"(start)",args})
const send=o=>console.log(JSON.stringify(o)), file=dir+"/session.jsonl"
const has=k=>args.includes(k)?args[args.indexOf(k)+1]:""
const model=has("--model")||"lab/deep", level=model==="lab/deep"?has("--thinking")||"high":"off"
const waits={}
const ask=(method,o)=>new Promise(ok=>{waits[method]=ok;send({type:"extension_ui_request",id:method,method,...o})})
const say=text=>{send({type:"message_start",message:{role:"assistant"}});send({type:"message_update",assistantMessageEvent:{type:"text_delta",delta:text}});send({type:"message_end",message:{role:"assistant",stopReason:"stop"}})}
const end=()=>send({type:"agent_end",willRetry:false}), settled=()=>send({type:"agent_settled"})
require("readline").createInterface({input:process.stdin}).on("line",async l=>{
 const r=JSON.parse(l), ok=data=>send({id:r.id,type:"response",command:r.type,success:true,data})
 note({method:r.type,params:r})
 if(r.type==="extension_ui_response")return waits[r.id](r)
 if(r.type==="get_state"){fs.writeFileSync(file,"");const [provider,id]=model.split("/");return ok({sessionFile:file,thinkingLevel:level,model:{provider,id,reasoning:id==="deep"}})}
 if(r.type==="abort"){ok();end();settled();return}
 if(r.type==="compact")return ok({summary:"in short: "+r.customInstructions})
 if(r.type!=="prompt")return
 ok({disposition:"started"})
 if(r.message==="hang")return say("working")
 if(r.message==="ask"){
  let a=await ask("select",{title:"Which?",options:["left","right"]}); say("select "+a.value)
  a=await ask("confirm",{title:"rm x",message:"sure?"}); say("confirm "+a.confirmed)
 }
 say("answer "+r.message); end()
 if(r.message==="long"){setTimeout(()=>send({type:"compaction_start",reason:"threshold"}),100);setTimeout(()=>{say("after the compaction");end();settled()},2600);return}
 settled()
})
process.stdin.on("end",()=>process.exit(0))
`

func lastingPiSession(t *testing.T) *codexFake {
	t.Helper()
	home := t.TempDir()
	h, sess := externalSession(t, "pi", lastingPi)
	var set proto.Settings
	h.call(proto.MethodSettings, nil, &set)
	set.External[0].Env = []string{"PI_CODING_AGENT_DIR=" + home}
	set.External[0].Args = []string{"--offline"}
	h.call(proto.MethodSetSettings, set, nil)
	return &codexFake{h, sess.ID, home}
}

// Pi lasts from turn to turn; another model starts it anew on the same
// session file, and what it takes is what the session shows.
func TestPiKeepsItsProcess(t *testing.T) {
	f := lastingPiSession(t)
	prompts := func() []codexCall { return f.calls("prompt") }
	f.turn(f.sid, "one")
	if m, e := f.session(); m != "lab/deep" || e != "high" {
		t.Errorf("the session shows %q %q", m, e)
	}
	f.call(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: "two", Images: []proto.Image{{MediaType: "image/png", Data: []byte("png")}}}, nil)
	waitUntil(t, 10*time.Second, "two", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) == 2 })
	if p := prompts(); p[0].PID != p[1].PID || p[1].Params["images"] == nil {
		t.Errorf("second turn: %+v", p[1])
	}
	f.set(proto.SessionUpdate{Model: ptr("lab/flat"), Effort: ptr("high")})
	f.turn(f.sid, "three")
	if m, e := f.session(); m != "lab/flat" || e != "" {
		t.Errorf("the session shows %q %q for a model that does not think", m, e)
	}
	f.turn(f.sid, "four")
	if p := prompts(); p[2].PID == p[1].PID || p[3].PID != p[2].PID {
		t.Errorf("processes: %d %d %d", p[1].PID, p[2].PID, p[3].PID)
	}
	starts := f.calls("(start)")
	if last := starts[len(starts)-1].Args; last[0] != "--offline" || !slices.Contains(last, filepath.Join(f.home, "session.jsonl")) || !slices.Contains(last, "lab/flat") {
		t.Errorf("started with %v", last)
	}
}

// A run may be followed by a compaction and more; a stop is Pi's to make.
func TestPiSettlesAndStops(t *testing.T) {
	f := lastingPiSession(t)
	f.turn(f.sid, "long")
	if log := logOf(t, f.rpcHarness, f.sid); !strings.Contains(log, "after the compaction") {
		t.Errorf("the turn ended early:\n%s", log)
	}
	f.call(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: "hang"}, nil)
	// Right after a turn a prompt may wait in the queue: nothing to stop yet.
	waitUntil(t, 10*time.Second, "the turn to run", func() bool { return len(f.calls("prompt")) == 2 && f.countEvents(f.sid, proto.EventTurnStart) == 2 })
	f.call(proto.MethodCancel, proto.SessionRef{SessionID: f.sid}, nil)
	waitUntil(t, 10*time.Second, "the stop", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) == 2 })
	if end := lastTurnEnd(t, f.rpcHarness, f.sid); !end.Stopped || end.Error != "" {
		t.Errorf("ended %+v", end)
	}
	waitUntil(t, 10*time.Second, "ready", func() bool {
		_, failed := f.try(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: "next"}, nil)
		return failed == nil
	})
	waitUntil(t, 10*time.Second, "next", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) >= 3 })
	if p := f.calls("prompt"); p[0].PID != p[len(p)-1].PID {
		t.Error("a stop ended the process")
	}
}

func TestPiAsksAndCompacts(t *testing.T) {
	f := lastingPiSession(t)
	f.call(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: "ask"}, nil)
	for i, ans := range []proto.ApprovalAnswer{{Allow: true, Text: "right"}, {Allow: true}} {
		waitUntil(t, 10*time.Second, "a request", func() bool { return f.countEvents(f.sid, proto.EventApprovalRequest) == i+1 })
		ans.SessionID, ans.ApprovalID = f.sid, f.asked(f.sid).ID
		f.call(proto.MethodApprovalRespond, ans, nil)
	}
	waitUntil(t, 10*time.Second, "the end", func() bool { return f.countEvents(f.sid, proto.EventTurnEnd) == 1 })
	if log := logOf(t, f.rpcHarness, f.sid); !strings.Contains(log, "select right") || !strings.Contains(log, "confirm true") {
		t.Errorf("answers:\n%s", log)
	}
	waitUntil(t, 10*time.Second, "the compaction", func() bool {
		_, failed := f.try(proto.MethodPrompt, proto.Prompt{SessionID: f.sid, Text: "/compact the bug", Compact: true}, nil)
		return failed == nil
	})
	e, _ := f.lastEvent(f.sid, proto.EventCompaction)
	var c proto.Compaction
	_ = json.Unmarshal(e.Data, &c)
	x, _ := f.st.GetSession(t.Context(), f.sid)
	if !strings.HasPrefix(c.Summary, "in short") || x.RemoteID == "" {
		t.Errorf("compaction %+v, session %q", c, x.RemoteID)
	}
}
