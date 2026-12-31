package ogma_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shqingda/versta/proto"
)

// fakeGrok answers planning with a plan and carries it out with a to-do list.
// "work" goes on until a message is let into the turn, which it refuses once
// as Grok does while the turn is not under way.
func fakeGrok(t *testing.T) (bin, log string) {
	t.Helper()
	dir := t.TempDir()
	bin, log = filepath.Join(dir, "grok"), filepath.Join(dir, "rpc.log")
	script := `#!/bin/sh
say() { printf '%s\n' '{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"g","update":'"$1"'}}'; }
text() { say '{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"'"$1"'"}}'; }
end() { echo '{"jsonrpc":"2.0","id":'$prompt',"result":{"stopReason":"end_turn"}}'; }
refused=
while IFS= read -r line; do
  printf '%s\n' "$line" >> "` + log + `"
  id=$(printf '%s' "$line" | sed -n 's/.*"id":\("\{0,1\}[-a-z0-9]*"\{0,1\}\),"jsonrpc".*/\1/p')
  case "$line" in
    *'"method":"initialize"'*) echo '{"id":'$id',"result":{"protocolVersion":1}}' ;;
    *'"method":"session/new"'*) echo '{"id":'$id',"result":{"sessionId":"g"}}' ;;
    *'"method":"_x.ai/interject"'*)
      if [ -z "$refused" ]; then refused=1; echo '{"id":'$id',"error":{"code":-32000,"message":"no turn is running"}}'; continue; fi
      echo '{"id":'$id',"result":{"result":{"status":"queued"}}}'
      text "steered"; end ;;
    *'"method":"session/prompt"'*)
      prompt=$id
      case "$line" in
        *'approved this plan'*)
          say '{"sessionUpdate":"plan","entries":[{"content":"a","status":"completed"},{"content":"b","status":"in_progress"}]}'
          sleep 1
          case "$line" in *"Tidy all"*) say '{"sessionUpdate":"plan","entries":[{"content":"a","status":"completed"},{"content":"b","status":"completed"}]}' ;; esac
          text "done"; end ;;
        *'plan mode'*'tidy all'*) text '# Tidy all\n\n1. Read it\n2. Change it\n'; end ;;
        *'plan mode'*) text '# Tidy up\n\n1. Read it\n2. Change it\n'; end ;;
        *'list it'*)
          say '{"sessionUpdate":"plan","entries":[{"content":"a","status":"completed"},{"content":"b","status":"pending"}]}'
          text "stopped there"; end ;;
        *) text "working" ;;
      esac ;;
    *) [ -n "$id" ] && echo '{"id":'$id',"result":{}}' ;;
  esac
done
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, log
}

func grokSession(t *testing.T) (h *rpcHarness, sid, log string) {
	t.Helper()
	bin, log := fakeGrok(t)
	work := t.TempDir()
	cmd, home := ogmaFixtureEnv(t)
	h = harnessAt(t, work, cmd, home, filepath.Join(t.TempDir(), "versta.db"))
	h.call(proto.MethodSetSettings, proto.Settings{External: []proto.ExternalAgent{{ID: "grok", Enabled: true, Path: bin}}}, nil)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Engine: "grok"}, &sess)
	return h, sess.ID, log
}

// "tidy all" ends with every step reported done, "tidy up" with one left.
func TestExternalPlanIsReviewedAndCarriedOut(t *testing.T) {
	t.Run("up", func(t *testing.T) { carryOutPlan(t, "up") })
	t.Run("all", func(t *testing.T) { carryOutPlan(t, "all") })
}

func carryOutPlan(t *testing.T, what string) {
	h, sid, _ := grokSession(t)
	agent := proto.AgentPlan
	h.call(proto.MethodSessionUpdate, proto.SessionUpdate{SessionID: sid, Agent: &agent}, nil)
	h.answer(sid, "tidy "+what)
	read := func() (p proto.Plan) {
		h.call(proto.MethodReadPlan, proto.SessionRef{SessionID: sid}, &p)
		return p
	}
	p := read()
	if p.Title != "Tidy "+what || p.Approved || len(p.Steps) != 2 || p.Steps[0].Text != "Read it" {
		t.Fatalf("%+v", p)
	}
	h.call(proto.MethodPlanAction, proto.PlanAction{SessionID: sid, PlanID: p.ID, Action: "approve"}, nil)
	waitUntil(t, 5*time.Second, "progress", func() bool {
		p = read()
		return p.Approved && p.Steps[0].Status == "completed" && p.Steps[1].Status == "in_progress" && p.Steps[1].Text == "Change it"
	})
	waitUntil(t, 5*time.Second, "the end", func() bool { p = read(); return p.TurnSeq > 0 })
	if what == "all" {
		if !p.Complete() || p.Pause != nil || p.Steps[1].Status != "completed" {
			t.Fatalf("lost reported completion: %+v", p)
		}
	} else if p.Complete() || p.Pause == nil || p.Pause.StepIndex != 2 || p.Steps[1].Status != "in_progress" {
		t.Fatalf("an unfinished step must survive the end of the turn: %+v", p)
	}
	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
	if snap.Session.Agent != "" {
		t.Fatalf("still planning: %+v", snap.Session)
	}
}

// Its own list for a task nobody planned is shown as it left it.
func TestExternalListIsKept(t *testing.T) {
	h, sid, _ := grokSession(t)
	h.answer(sid, "list it")
	var p proto.Plan
	h.call(proto.MethodReadPlan, proto.SessionRef{SessionID: sid}, &p)
	if !p.List || p.TurnSeq == 0 || p.Pause != nil || len(p.Steps) != 2 || p.Steps[1].Status != "pending" {
		t.Fatalf("%+v", p)
	}
}

// Sent right after the prompt, with a picture and a video, it still goes into
// the turn: offered again once refused, the files by their place on disk.
func TestGrokTakesMessageWithFilesIntoTurn(t *testing.T) {
	h, sid, log := grokSession(t)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "work"}, nil)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: "look", Steer: true, Images: []proto.Image{
		{Name: "shot.png", MediaType: "image/png", Data: []byte("\x89PNG\r\n\x1a\n")},
		{Name: "clip.mov", MediaType: "video/quicktime", Path: "/tmp/clip.mov"},
	}}, nil)
	waitUntil(t, 10*time.Second, "the turn's end", func() bool { return h.countEvents(sid, proto.EventTurnEnd) == 1 })
	if n := strings.Count(mustRead(t, log), `"method":"session/prompt"`); n != 1 {
		t.Fatalf("%d turns", n)
	}
	last := ""
	for line := range strings.Lines(mustRead(t, log)) {
		if strings.Contains(line, "_x.ai/interject") {
			last = line
		}
	}
	at := strings.Index(last, "/attachments/"+sid)
	if at < 0 || !strings.Contains(last, "shot.png") || !strings.Contains(last, "/tmp/clip.mov") {
		t.Fatal(last)
	}
	var snap proto.Snapshot
	h.call(proto.MethodSessionGet, proto.SessionRef{SessionID: sid}, &snap)
	if len(snap.Queued) != 0 {
		t.Fatalf("still queued: %+v", snap.Queued)
	}
}
