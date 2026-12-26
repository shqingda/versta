package ogma_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// logOf tells a session's messages in a line each.
func logOf(t *testing.T, h *rpcHarness, sid string) string {
	t.Helper()
	evs, err := h.st.Events(t.Context(), sid, 0, 0, proto.EventMessage)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range evs {
		var m proto.Message
		if err := json.Unmarshal(e.Data, &m); err != nil {
			t.Fatal(err)
		}
		for _, p := range m.Parts {
			switch {
			case p.Thinking != nil:
				out = append(out, "thinks "+p.Thinking.Text)
			case p.ToolCall != nil:
				out = append(out, "calls "+p.ToolCall.Name+" "+string(p.ToolCall.Args))
			case p.ToolResult != nil:
				how := "ok"
				if p.ToolResult.IsError {
					how = "failed"
				}
				out = append(out, how+" "+p.ToolResult.Content)
			default:
				out = append(out, string(m.Role)+" "+p.Text)
			}
		}
	}
	return strings.Join(out, "\n")
}

func wantLog(t *testing.T, got string, want ...string) {
	t.Helper()
	if w := strings.Join(want, "\n"); got != w {
		t.Errorf("got\n%s\n\nwant\n%s", got, w)
	}
}

// Claude Code asks for what its mode does not allow, and what it and its
// sub-agents do shows.
func TestClaudeSteps(t *testing.T) {
	const script = `#!/usr/bin/env node
const say=o=>console.log(JSON.stringify(o))
const said=(content,parent)=>say({type:"assistant",session_id:"s",parent_tool_use_id:parent??null,message:{content}})
const got=(content)=>say({type:"user",session_id:"s",message:{content}})
const waits={}
const ask=(id,tool_name,input)=>new Promise(ok=>{waits[id]=ok;say({type:"control_request",request_id:id,request:{subtype:"can_use_tool",tool_name,input,tool_use_id:id}})})
let n=0
require("readline").createInterface({input:process.stdin}).on("line",async l=>{
 const m=JSON.parse(l)
 if(m.type==="control_response")return waits[m.response.request_id](m.response.response)
 if(m.type!=="user")return
 say({type:"system",subtype:"init",session_id:"s"})
 said([{type:"thinking",thinking:"hmm"},{type:"text",text:"Looking."}])
 said([{type:"tool_use",id:"t1",name:"Bash",input:{command:"ls"}}])
 let r=await ask("t1","Bash",{command:"ls"})
 got([{type:"tool_result",tool_use_id:"t1",content:r.behavior+" "+r.updatedInput?.command}])
 said([{type:"tool_use",id:"t2",name:"Edit",input:{file_path:"/a.txt",old_string:"x",new_string:"y"}}])
 r=await ask("t2","Edit",{file_path:"/a.txt",old_string:"x",new_string:"y"})
 got([{type:"tool_result",tool_use_id:"t2",content:r.behavior+": "+r.message,is_error:true}])
 said([{type:"tool_use",id:"t3",name:"Task",input:{description:"look",prompt:"p"}}])
 said([{type:"text",text:"inner"},{type:"tool_use",id:"i1",name:"Read",input:{file_path:"/b.txt"}}],"t3")
 got([{type:"tool_result",tool_use_id:"t3",content:[{type:"text",text:"found"}]}])
 const input={questions:[{question:"Color?",options:[{label:"red"},{label:"blue"}]},{question:"Size?",options:[{label:"big"}]}]}
 r=await ask("q","AskUserQuestion",input)
 said([{type:"text",text:JSON.stringify(r.updatedInput.answers)}])
 say({type:"result",subtype:"success",session_id:"s"})
})
`
	h, sess := externalSession(t, "claude", script)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "go"}, nil)
	for i, ans := range []proto.ApprovalAnswer{{Allow: true}, {Text: "not that one"}, {Allow: true, Text: "blue"}, {Allow: true, Text: "small"}} {
		waitUntil(t, 10*time.Second, fmt.Sprint("request ", i), func() bool { return h.countEvents(sess.ID, proto.EventApprovalRequest) == i+1 })
		e, _ := h.lastEvent(sess.ID, proto.EventApprovalRequest)
		var a proto.Approval
		_ = json.Unmarshal(e.Data, &a)
		if i == 0 && (a.Command != "ls" || a.Kind != "exec" || a.CallID != "t1") || i == 1 && (a.Kind != "write" || a.Paths[0] != "/a.txt") || i == 2 && (a.Question != "Color?" || len(a.Options) != 2) {
			t.Errorf("request %d: %+v", i, a)
		}
		ans.SessionID, ans.ApprovalID = sess.ID, a.ID
		h.call(proto.MethodApprovalRespond, ans, nil)
	}
	waitUntil(t, 10*time.Second, "end", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) == 1 })
	wantLog(t, logOf(t, h, sess.ID), "user go", "thinks hmm", "assistant Looking.",
		`calls shell {"command":"ls"}`, "ok allow ls",
		`calls edit_file {"new_text":"y","old_text":"x","path":"/a.txt"}`, "failed deny: not that one",
		`calls task {"description":"look","prompt":"p"}`, "ok found",
		`assistant {"Color?":"blue","Size?":"small"}`)
	e, _ := h.lastEvent(sess.ID, proto.EventTaskStep)
	var st proto.TaskStep
	if _ = json.Unmarshal(e.Data, &st); st.CallID != "t3" || st.Call.Name != "read_file" {
		t.Errorf("sub-agent's step %+v", st)
	}
}

func TestCodexSteps(t *testing.T) {
	const script = `#!/usr/bin/env node
const send=o=>console.log(JSON.stringify(o))
const item=(m,item)=>send({method:"item/"+m,params:{threadId:"t",item}})
require("readline").createInterface({input:process.stdin}).on("line",l=>{
 const r=JSON.parse(l)
 if(r.method==="initialize")send({id:r.id,result:{}})
 if(r.method==="thread/start")send({id:r.id,result:{thread:{id:"t"}}})
 if(r.method!=="turn/start")return
 send({id:r.id,result:{turn:{id:"u"}}})
 send({method:"item/reasoning/summaryTextDelta",params:{threadId:"t",delta:"hmm"}})
 item("started",{type:"commandExecution",id:"c",command:"ls",status:"inProgress"})
 send({method:"item/commandExecution/outputDelta",params:{threadId:"t",itemId:"c",delta:"a.t"}})
 item("completed",{type:"commandExecution",id:"c",command:"ls",status:"completed",aggregatedOutput:"a.txt\n",exitCode:0})
 item("completed",{type:"fileChange",id:"f",status:"completed",changes:[
  {path:"/a.txt",kind:{type:"update",move_path:null},diff:"@@ -3,2 +3,2 @@\n same\n-old\n+new\n"},
  {path:"/b.txt",kind:{type:"add"},diff:"fresh\n"}]})
 item("completed",{type:"mcpToolCall",id:"m",server:"git",tool:"log",arguments:{n:1},status:"failed",error:{message:"no"}})
 item("started",{type:"webSearch",id:"w",query:"go"})
 item("completed",{type:"agentMessage",id:"a",text:"Done."})
 send({method:"turn/completed",params:{threadId:"t",turn:{id:"u",status:"completed"}}})
})
`
	h, sess := externalSession(t, "codex", script)
	h.turn(sess.ID, "go")
	wantLog(t, logOf(t, h, sess.ID), "user go", "thinks hmm",
		`calls shell {"command":"ls"}`, "ok a.txt\n",
		`calls edit_file {"edits":[{"old_text":"same\nold\n","new_text":"same\nnew\n","line":3}],"path":"/a.txt"}`, "ok Edited /a.txt (1 replacement at line 3)",
		`calls write_file {"content":"fresh\n","path":"/b.txt"}`, "ok Wrote /b.txt",
		`calls mcp__git__log {"n":1}`, "failed no",
		"assistant Done.",
		`calls web_search {"query":"go"}`, "failed The turn ended before this call finished.")
	e, _ := h.lastEvent(sess.ID, proto.EventToolOutput)
	var live proto.ToolOutput
	if _ = json.Unmarshal(e.Data, &live); live.CallID != "c" || live.Text != "a.t" {
		t.Errorf("output while it runs %+v", live)
	}
}

// An ACP agent's calls, in both versions: v1 through Grok's runner, v2
// through a custom agent's.
func TestACPSteps(t *testing.T) {
	const script = `#!/usr/bin/env node
const v=VERSION
const send=o=>console.log(JSON.stringify({jsonrpc:"2.0",...o}))
const up=update=>send({method:"session/update",params:{sessionId:"s",update}})
require("readline").createInterface({input:process.stdin}).on("line",l=>{
 const r=JSON.parse(l)
 if(r.method==="initialize")send({id:r.id,result:{protocolVersion:v,info:{name:"fake",version:"1"},capabilities:{}}})
 if(r.method==="session/new")send({id:r.id,result:{sessionId:"s"}})
 if(r.method!=="session/prompt")return
 if(v===2){send({id:r.id,result:{}});up({sessionUpdate:"state_update",state:"running"})}
 up({sessionUpdate:"agent_thought_chunk",messageId:"h",content:{type:"text",text:"hmm"}})
 up({sessionUpdate:"agent_message_chunk",messageId:"m",content:{type:"text",text:"Looking."}})
 up({sessionUpdate:v===1?"tool_call":"tool_call_update",toolCallId:"1",title:"ls -la",kind:"execute",status:"in_progress"})
 up({sessionUpdate:"tool_call_update",toolCallId:"1",status:"completed",content:[{type:"content",content:{type:"text",text:"a.txt"}}]})
 up({sessionUpdate:v===1?"tool_call":"tool_call_update",toolCallId:"2",title:"Read a.txt",kind:"read",status:"in_progress",locations:[{path:"/a.txt"}]})
 up({sessionUpdate:"tool_call_update",toolCallId:"2",status:"failed"})
 if(v===1){
  up({sessionUpdate:"tool_call",toolCallId:"3",title:"Edit",kind:"edit",status:"in_progress"})
  up({sessionUpdate:"tool_call_update",toolCallId:"3",status:"completed",content:[{type:"diff",path:"/a.txt",oldText:"x",newText:"y"}]})
  send({id:r.id,result:{stopReason:"end_turn"}})
 } else up({sessionUpdate:"state_update",state:"idle",stopReason:"end_turn"})
})
`
	for version, engine := range map[string]string{"1": "grok", "2": "acp:fake"} {
		t.Run("v"+version, func(t *testing.T) {
			h, sess := externalSession(t, engine, strings.Replace(script, "VERSION", version, 1))
			h.turn(sess.ID, "go")
			want := []string{"user go", "thinks hmm", "assistant Looking.",
				`calls shell {"command":"ls -la"}`, "ok a.txt",
				`calls read_file {"path":"/a.txt"}`, "failed "}
			if version == "1" {
				want = append(want, `calls edit_file {"new_text":"y","old_text":"x","path":"/a.txt"}`, "ok Edited /a.txt")
			}
			wantLog(t, logOf(t, h, sess.ID), want...)
		})
	}
}

func TestPiSteps(t *testing.T) {
	const script = `#!/usr/bin/env node
const send=o=>console.log(JSON.stringify(o))
require("readline").createInterface({input:process.stdin}).on("line",l=>{
 const r=JSON.parse(l)
 if(r.id==="1")return send({id:"1",type:"response",success:true,data:{}})
 send({id:"2",type:"response",success:true})
 send({type:"message_update",assistantMessageEvent:{type:"thinking_delta",delta:"hmm"}})
 send({type:"tool_execution_start",toolCallId:"1",toolName:"edit",args:{path:"a.txt",edits:[{oldText:"x",newText:"y"}]}})
 send({type:"tool_execution_end",toolCallId:"1",toolName:"edit",result:{content:[{type:"text",text:"ok"}]},isError:false})
 send({type:"agent_end",willRetry:false})
})
`
	h, sess := externalSession(t, "pi", script)
	h.turn(sess.ID, "go")
	wantLog(t, logOf(t, h, sess.ID), "user go", "thinks hmm",
		`calls edit_file {"edits":[{"new_text":"y","old_text":"x"}],"path":"a.txt"}`, "ok Edited a.txt")
}

// Stopping a custom agent stops what its script started too.
func TestStoppedACPAgentLeavesNothing(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	script := `#!/bin/sh
sleep 300 &
echo $! > ` + pidFile + `
while read -r line; do
 case "$line" in
  *'"initialize"'*) id=$(printf '%s' "$line" | sed 's/.*"id":\([0-9]*\).*/\1/'); echo '{"jsonrpc":"2.0","id":'$id',"result":{"protocolVersion":2,"info":{"name":"f","version":"1"},"capabilities":{}}}' ;;
  *'"session/new"'*) id=$(printf '%s' "$line" | sed 's/.*"id":\([0-9]*\).*/\1/'); echo '{"jsonrpc":"2.0","id":'$id',"result":{"sessionId":"s"}}' ;;
  *'"session/prompt"'*) id=$(printf '%s' "$line" | sed 's/.*"id":\([0-9]*\).*/\1/'); echo '{"jsonrpc":"2.0","id":'$id',"result":{}}' ;;
 esac
done
`
	h, sess := externalSession(t, "acp:fake", script)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: "go"}, nil)
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sess.ID}, nil)
	waitUntil(t, 10*time.Second, "end", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) == 1 })
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, 5*time.Second, "its child to exit", func() bool { return syscall.Kill(pid, 0) != nil })
}

// Compacting what came before a turn gives the agent a session of its own,
// with that turn and the later ones whole.
func TestExternalSummarizeBefore(t *testing.T) {
	h, sess := externalSession(t, "acp:fake", "#!/bin/sh\n")
	_ = h.st.SetRemoteID(t.Context(), sess.ID, "old")
	say(t, h, sess.ID, proto.User, strings.Repeat("early ", 10000))
	start, err := h.st.Append(t.Context(), sess.ID, proto.EventTurnStart, proto.TurnStart{Text: "later"})
	if err != nil {
		t.Fatal(err)
	}
	say(t, h, sess.ID, proto.User, "later "+strings.Repeat("word ", 1000)+"end")
	h.call(proto.MethodRewind, proto.Rewind{SessionID: sess.ID, TurnSeq: start.Seq, Action: "summarize_before"}, nil)
	x, err := h.st.GetSession(t.Context(), sess.ID)
	if err != nil || x.RemoteID != "" {
		t.Errorf("still bound to %q, %v", x.RemoteID, err)
	}
	seed, err := h.st.Setting(t.Context(), store.HistorySeedKey(sess.ID))
	if err != nil || len(seed) > 20000 || !strings.Contains(string(seed), "user: later word") || !strings.HasSuffix(string(seed), "end") {
		t.Errorf("seed of %d bytes, %v", len(seed), err)
	}
}
