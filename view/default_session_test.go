package view

import (
	"encoding/json"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/proto"
)

func TestDefaultAgentReplacesFreshSession(t *testing.T) {
	for _, target := range []string{"pi", ""} {
		s := composing(t)
		dir := s.c.Current.Cwd
		s.c.Current.Empty = true
		s.c.Settings.Account = "xai"
		s.c.Settings.Model = "old"
		s.c.Settings.Effort = "high"
		patch := SettingsPatch{DefaultEngine: &target}
		model := "grok-4.7"
		if target == "" {
			s.c.Settings.DefaultEngine, s.c.Current.Engine = "pi", "pi"
			patch.Model = &model
		}
		draftCmds, err := s.c.SetDraft("s", "keep this draft")
		if err != nil {
			t.Fatal(err)
		}
		s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: draftCmds[0].ID})
		s.c.DraftImages = []proto.Image{{Name: "note.txt"}}
		cmds, err := s.updateSettings(patch)
		if err != nil || len(cmds) != 2 || cmds[0].Method != proto.MethodSetSettings || cmds[1].Method != proto.MethodSessionCreate || !s.movingFresh {
			t.Fatalf("default %q: %v %v", target, cmds, err)
		}
		var req proto.SessionCreate
		if err := json.Unmarshal(cmds[1].Params, &req); err != nil || req.Engine != target || req.Cwd != dir {
			t.Fatalf("request: %+v %v", req, err)
		}
		if target == "" && (req.Account != "xai" || req.Model != model || req.Effort != "high") {
			t.Fatalf("stale default: %+v", req)
		}
		if target != "" && (req.Account != "" || req.Model != "" || req.Effort != "") {
			t.Fatalf("leaked Ogma preferences: %+v", req)
		}
		session := proto.Session{ID: "replacement", Engine: target, Cwd: dir, Empty: true}
		response := func(id string, v any) []proto.Command {
			data, _ := json.Marshal(v)
			return s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: id, Result: data})
		}
		next := response(cmds[1].ID, session)
		if len(next) < 3 || next[0].Method != proto.MethodDraftSet || next[1].Method != proto.MethodDraftSet || next[2].Method != proto.MethodSessionGet {
			t.Fatalf("draft order: %+v", next)
		}
		var text, images proto.DraftSet
		if json.Unmarshal(next[0].Params, &text) != nil || json.Unmarshal(next[1].Params, &images) != nil || text.SessionID != session.ID || text.Text != "keep this draft" || images.SessionID != session.ID || images.Images == nil || (*images.Images)[0].Name != "note.txt" {
			t.Fatal("draft lost")
		}
		response(next[2].ID, proto.Snapshot{Session: session, Draft: text.Text, DraftImages: *images.Images})
		if s.c.Current == nil || s.c.Current.Engine != target || s.c.Draft != text.Text {
			t.Fatal("current session was not rebound")
		}
	}
}

func TestDefaultAgentLeavesStartedSessionAlone(t *testing.T) {
	for _, state := range []string{"messages", "busy", "queued"} {
		s := composing(t)
		switch state {
		case "messages":
			s.c.Entries = []*client.Entry{{}}
		case "busy":
			s.c.Busy = true
		case "queued":
			s.c.Queued = []proto.Queued{{}}
		}
		pi := "pi"
		cmds, err := s.updateSettings(SettingsPatch{DefaultEngine: &pi})
		if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodSetSettings || s.c.Current.Engine != "" || s.c.Settings.DefaultEngine != pi {
			t.Fatalf("%s: %v %v", state, cmds, err)
		}
	}
}

func TestDefaultModelUpdatesOgmaOnly(t *testing.T) {
	s := composing(t)
	model := "grok-4.7"
	cmds, err := s.updateSettings(SettingsPatch{Model: &model})
	if err != nil || len(cmds) != 2 || cmds[1].Method != proto.MethodSessionUpdate {
		t.Fatalf("same engine: %v %v", cmds, err)
	}
	var u proto.SessionUpdate
	if json.Unmarshal(cmds[1].Params, &u) != nil || u.SessionID != "s" || u.Model == nil || *u.Model != model {
		t.Fatalf("model patch: %+v", u)
	}
	s.c.Current.Engine = "pi"
	account := "xai"
	cmds, err = s.updateSettings(SettingsPatch{Account: &account})
	if err != nil || len(cmds) != 1 || cmds[0].Method != proto.MethodSetSettings {
		t.Fatal("sent Ogma account to external agent")
	}
}
