package view

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shqingda/versta/client"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

func draftReply(t *testing.T, s *Store, cmd proto.Command, result any) []proto.Command {
	t.Helper()
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	return s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmd.ID, Result: data})
}

func TestAgentDraftOnlySelectedText(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, action := range []string{"review", "handoff"} {
		t.Run(action, func(t *testing.T) {
			s := withPi(t)
			source := s.c.Current
			source.Mode = "full"
			s.c.Draft, s.c.DraftImages = "private draft", []proto.Image{{Name: "private.png"}}
			const selected = "  /review\nselected text"
			cmds, err := s.prepareAgentDraft(source.ID, "pi", "xai", action, selected)
			if err != nil || len(cmds) != 1 {
				t.Fatalf("create: %v %v", cmds, err)
			}
			c := created(t, cmds)
			cwd, prefix := source.Cwd, locales.AgentHandoffInstruction()
			if action == "review" {
				cwd, prefix = noProjectPath(), locales.AgentReviewInstruction()
			}
			if c.Engine != "pi" || c.Model != "xai/grok" || c.Mode != "ask" || c.Cwd != cwd ||
				c.Worktree || strings.Contains(string(cmds[0].Params), "private") || strings.Contains(string(cmds[0].Params), "selected text") {
				t.Fatalf("unexpected creation data: %+v", c)
			}
			target := proto.Session{ID: "target", Empty: true, Engine: c.Engine, Cwd: c.Cwd, Mode: c.Mode}
			next := draftReply(t, s, cmds[0], target)
			if len(next) != 1 || next[0].Method != proto.MethodDraftSet {
				t.Fatalf("must write only the draft: %+v", next)
			}
			var draft proto.DraftSet
			if json.Unmarshal(next[0].Params, &draft) != nil || draft.SessionID != target.ID || draft.Images != nil ||
				draft.Text != prefix+"\n\n"+selected || draft.Expected != proto.DraftRevision(nil) {
				t.Fatalf("wrong draft: %+v", draft)
			}
			if s.c.Current != source || s.c.Draft != "private draft" || len(s.c.DraftImages) != 1 {
				t.Fatal("source changed before draft was saved")
			}
			next = draftReply(t, s, next[0], nil)
			if len(next) != 1 || next[0].Method != proto.MethodSessionGet {
				t.Fatalf("must open the new conversation without sending: %+v", next)
			}
			next = draftReply(t, s, next[0], proto.Snapshot{Session: target, Draft: draft.Text})
			if len(next) != 1 || next[0].Method != proto.MethodEvents || s.c.Current.ID != target.ID ||
				s.c.Draft != draft.Text || len(s.c.DraftImages) > 0 {
				t.Fatalf("target opened with wrong draft: %+v", next)
			}
		})
	}
}

func TestAgentDraftRejectsInvalidRequests(t *testing.T) {
	s := withPi(t)
	for _, req := range [][5]string{
		{"not-current", "pi", "", "review", "text"},
		{"s", "pi", "unknown", "review", "text"},
		{"s", "", "", "review", "text"},
		{"s", "unknown", "", "handoff", "text"},
		{"s", "codex", "", "handoff", "text"}, // signed out
		{"s", "pi", "", "send", "text"},
		{"s", "pi", "", "review", "   "},
		{"s", "pi", "", "handoff", strings.Repeat("内", 22000)},
	} {
		if cmds, err := s.prepareAgentDraft(req[0], req[1], req[2], req[3], req[4]); err == nil || len(cmds) != 0 {
			t.Fatalf("unexpected draft for %q: %+v", req[:4], cmds)
		}
	}
}

func TestAgentDraftFailureLeavesSourceIntact(t *testing.T) {
	for _, stage := range []string{"create", "wrong-target", "write", "read", "conflict", "switch"} {
		t.Run(stage, func(t *testing.T) {
			s := withPi(t)
			source := s.c.Current
			s.c.Draft = "keep"
			s.c.DraftImages = []proto.Image{{Name: "keep.png"}}
			cmds, err := s.prepareAgentDraft("s", "pi", "xai", "handoff", "selected")
			if err != nil {
				t.Fatal(err)
			}
			target := proto.Session{ID: "target", Empty: true, Engine: "pi", Cwd: source.Cwd, Mode: "ask"}
			switch stage {
			case "wrong-target":
				target.Mode = "full"
				cmds = draftReply(t, s, cmds[0], target)
			case "switch":
				s.c.Current = &proto.Session{ID: "moved"}
				if next := draftReply(t, s, cmds[0], target); len(next) != 0 || s.c.Current.ID != "moved" {
					t.Fatal("late result affected another session")
				}
				return
			default:
				if stage != "create" {
					cmds = draftReply(t, s, cmds[0], target)
				}
				if stage == "read" || stage == "conflict" {
					cmds = draftReply(t, s, cmds[0], nil)
				}
				if stage == "conflict" {
					cmds = draftReply(t, s, cmds[0], proto.Snapshot{Session: target, Draft: "other draft"})
					break
				}
				cmds = s.c.Receive(proto.Frame{Type: proto.FrameResponse, ID: cmds[0].ID, Error: &proto.Error{Message: "unavailable"}})
			}
			if len(cmds) > 0 || s.c.Phase != client.Ready || s.c.Current != source || s.c.Draft != "keep" ||
				len(s.c.DraftImages) != 1 || s.c.DraftImages[0].Name != "keep.png" {
				t.Fatal("failed staging lost the original draft")
			}
		})
	}
}
