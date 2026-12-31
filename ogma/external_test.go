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

// Switch between all five assistants in one project. Start a fresh server
// against the same database, then revisit them in reverse order. Each CLI
// should see only its own two prompts, never a draft or another agent's text.
func TestExternalAssistantRoundTrip(t *testing.T) {
	work, home, db := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "test.db")
	t.Setenv("HOME", home)
	var settings proto.Settings
	dirs := map[string]string{}
	for _, a := range []struct{ engine, cli string }{
		{"codex", lastingCodex}, {"claude", lastingClaude}, {"grok", lastingACP},
		{"pi", lastingPi}, {"opencode", lastingACP},
	} {
		dir := t.TempDir()
		dirs[a.engine] = dir
		path := filepath.Join(dir, "agent-fake")
		if err := os.WriteFile(path, []byte(a.cli), 0700); err != nil {
			t.Fatal(err)
		}
		if a.engine == "codex" {
			if err := os.WriteFile(filepath.Join(dir, "auth.json"), []byte("fixture"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		settings.External = append(settings.External, proto.ExternalAgent{
			ID: a.engine, Enabled: true, Path: path,
			Env: []string{"CODEX_HOME=" + dir, "PI_CODING_AGENT_DIR=" + dir},
		})
	}
	ids := map[string]string{}
	open := func(t *testing.T) *rpcHarness {
		h := harnessAt(t, work, []string{"/usr/bin/false"}, home, db)
		h.call(proto.MethodSetSettings, settings, nil)
		return h
	}
	if !t.Run("connect", func(t *testing.T) {
		h := open(t)
		for _, a := range settings.External {
			var s proto.Session
			h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: a.ID}, &s)
			ids[a.ID] = s.ID
			h.turn(s.ID, "first-"+a.ID)
			h.call(proto.MethodDraftSet, proto.DraftSet{SessionID: s.ID, Text: "unsent-" + a.ID}, nil)
		}
	}) {
		return
	}
	h := open(t)
	for _, a := range slices.Backward(settings.External) {
		id := ids[a.ID]
		var snap proto.Snapshot
		h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: id}, &snap)
		if snap.Session.Engine != a.ID || snap.Session.Cwd != work || snap.Draft != "unsent-"+a.ID {
			t.Fatalf("wrong session, project or draft for %s", a.ID)
		}
		h.turn(id, "second-"+a.ID)
		if end := lastTurnEnd(t, h, id); end.Error != "" || end.Stopped {
			t.Fatalf("%s did not finish: %+v", a.ID, end)
		}
		log := mustRead(t, filepath.Join(dirs[a.ID], "log"))
		for engine := range dirs {
			for _, prefix := range []string{"first-", "second-"} {
				if strings.Contains(log, prefix+engine) != (engine == a.ID) {
					t.Fatalf("%s CLI received the wrong conversation for %s%s", a.ID, prefix, engine)
				}
			}
		}
		if strings.Contains(log, "unsent-") {
			t.Fatalf("%s received an unsent draft", a.ID)
		}
		f := codexFake{h, id, dirs[a.ID]}
		switch a.ID {
		case "codex":
			if calls := f.calls("thread/resume"); len(calls) != 1 || calls[0].Params["threadId"] != "thread-1" {
				t.Errorf("Codex did not resume the original thread: %+v", calls)
			}
		case "grok", "opencode":
			if calls := f.calls("session/resume"); len(calls) != 1 || calls[0].Params["sessionId"] != "s" {
				t.Errorf("%s did not resume the original session: %+v", a.ID, calls)
			}
		case "claude", "pi":
			flag, key := "--resume", "s"
			if a.ID == "pi" {
				flag, key = "--session", filepath.Join(f.home, "session.jsonl")
			}
			starts := f.calls("(start)")
			if len(starts) != 2 || !slices.Contains(starts[1].Args, flag) || !slices.Contains(starts[1].Args, key) {
				t.Errorf("%s did not resume the original session: %+v", a.ID, starts)
			}
		}
	}
}

func TestExternalSession(t *testing.T) {
	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	db := filepath.Join(t.TempDir(), "test.db")
	path := filepath.Join(t.TempDir(), "codex")
	// No real CLI or user credentials. Ask for approval on the first turn
	// and echo the thread method on both turns so resume is observable.
	if err := os.WriteFile(path, []byte(`#!/usr/bin/env node
const send = o => console.log(JSON.stringify(o))
let method, turn
const done = () => {
 send({method:"item/agentMessage/delta",params:{threadId:"fixture",delta:method}})
 send({method:"turn/completed",params:{threadId:"fixture",turn:{status:"completed"}}})
}
require("readline").createInterface({input:process.stdin}).on("line",line=>{
 const r=JSON.parse(line)
 if(r.id==="ask"){ if(r.result.decision!=="accept")process.exit(1); return done() }
 if(r.id===undefined)return
 switch(r.method){
 case "initialize": return send({id:r.id,result:{}})
 case "thread/resume": if(r.params.threadId!=="fixture")process.exit(1)
 case "thread/start":
  method=r.method
  return send({id:r.id,result:{thread:{id:"fixture"}}})
 case "turn/start":
  send({id:r.id,result:{turn:{id:"t"}}})
  if(r.params.input[0].text==="slow")return
  if(method==="thread/start")return send({id:"ask",method:"item/commandExecution/requestApproval",params:{threadId:"fixture",command:"pwd"}})
  return done()
 }
 send({id:r.id,error:{message:"no such method"}})
})
`), 0700); err != nil {
		t.Fatal(err)
	}
	var sid string
	if !t.Run("start", func(t *testing.T) {
		h := harnessAt(t, work, cmd, home, db)
		h.call(proto.MethodSetSettings, proto.Settings{DefaultEngine: "codex", External: []proto.ExternalAgent{{ID: "codex", Enabled: true, Path: path}}}, nil)
		var sess proto.Session
		h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "default"}, &sess)
		sid = sess.ID
		h.turn(sid, "first")
		if h.countEvents(sid, proto.EventApprovalRequest) != 1 {
			t.Fatal("missing approval")
		}

	}) {
		return
	}
	h := harnessAt(t, work, cmd, home, db)
	h.nextID = 100
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "codex", Enabled: true, Path: path}}}, nil)
	builtin := h.session(work)
	if builtin.Engine != "" {
		t.Fatal("default did not return to Ogma")
	}
	h.turn(builtin.ID, "builtin")
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "second"}, nil)
	waitUntil(t, 5*time.Second, "second answer", func() bool { return h.countEvents(sid, proto.EventTurnEnd) > 0 })
	var page proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sid}, &page)
	b, _ := json.Marshal(page.Events)
	if !strings.Contains(string(b), "thread/start") || !strings.Contains(string(b), "thread/resume") {
		t.Fatalf("missing answer %s", b)
	}
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "slow"}, nil)
	h.call(proto.MethodCancel, proto.SessionRef{SessionID: sid}, nil)
	waitUntil(t, 5*time.Second, "stop", func() bool { return h.countEvents(sid, proto.EventTurnEnd) == 2 })
	// Empty settings re-enable Codex on PATH. Disable the working fixture
	// explicitly so a missing executable cannot satisfy this assertion.
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "codex", Enabled: false, Path: path}}}, nil)
	if _, err := h.try(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "disabled"}, nil); err == nil || !strings.Contains(err.Message, "external agent disabled") {
		t.Fatalf("expected disabled CLI rejection, got %v", err)
	}
}

func TestExternalACP(t *testing.T) {
	work := t.TempDir()
	h := startHarness(t, work)
	cmd, home := ogmaFixtureEnv(t)
	path := filepath.Join(t.TempDir(), "agent")
	wrapper := "#!/bin/sh\nexec"
	for _, arg := range append(cmd, "--acp", "--home", home, "--cwd", work, "--provider", "fixture", "--model", "m") {
		wrapper += fmt.Sprintf(" %q", arg)
	}
	if err := os.WriteFile(path, []byte(wrapper+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	id := "acp:" + path
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: id, Enabled: true, Path: path}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: id}, &sess)
	for i, p := range []string{"one", "two"} {
		h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: p}, nil)
		waitUntil(t, 10*time.Second, "reply", func() bool { return h.countEvents(sess.ID, proto.EventTurnEnd) > i })
	}
	var page proto.EventPage
	h.call(proto.MethodEvents, proto.EventsQuery{SessionID: sess.ID}, &page)
	b, _ := json.Marshal(page.Events)
	if !strings.Contains(string(b), "echo: two") {
		t.Fatal("missing ACP reply")
	}
}
