package ogma

import (
	"context"
	_ "embed"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host/store"
	"github.com/shqingda/versta/proto"
)

// What an agent is told of the panels its replies may hold (loomkit). Ogma,
// Claude and Pi have it in their system prompt. The others take none that
// leaves the user's own in place, so it goes along with the first prompt, and
// again once a compaction dropped it.

//go:embed loomkit-prompt.txt
var loomkitPrompt string

//go:embed loomkit-tools.txt
var loomkitTools string

// App frames are interpreted by Versta itself. They do not require an agent
// tool, a provider extension or permission to execute anything on the host.
//
//go:embed loomkit-app.txt
var loomkitApp string

func panelInstructions(tools bool) string {
	text := strings.TrimSpace(loomkitPrompt)
	if tools {
		text += "\n" + strings.TrimSpace(loomkitTools)
	}
	return text + "\n" + strings.TrimSpace(loomkitApp)
}

// wantsUI is a reply asked for as something to operate. Ordinary words such as
// compare, chart or 交互 are not enough: work on code is full of them.
var wantsUI = regexp.MustCompile(`(?i)\b(loomkit|versta-ui)\b|用(一个|个)?(可)?交互式?(的)?(图表|卡片|界面|面板|工具)|\b(with|as|using) an interactive (chart|panel|card|tool)\b`)

// Small models sometimes copy example numbers or generate buttons with no
// handler. Supply a value-free shape only for explicit interactive counters.
var countControl = regexp.MustCompile(`(?i)计数器|每(次|点|按|批).{0,16}(加|减|处理|剩余)|\b(counter|countdown|each click|per click|per batch)\b`)

func counterHint(text string) string {
	if strings.HasPrefix(text, "/") || !wantsUI.MatchString(text) || !countControl.MatchString(text) {
		return ""
	}
	return "\n\n[Versta: Use this single block for a counter. Replace the placeholders from the user request. For countdowns MIN is 0, STEP negative. No extra controls: Versta stops at the limit and supplies draft and reset.\n```loomkit\n" +
		`{"title":"…","blocks":[{"type":"stepper","id":"n","label":"…","action":"…","min":MIN,"max":MAX,"value":START,"step":STEP}]}` +
		"\n```\n]"
}

// Ogma keeps the tools of MCP servers back until it searches for them, so it
// is told of the one it would not know to look for.
const pageToolNote = "\n\nVersta has a browser for you. After you make or change a web page or a local web app, try it there before you say it is done: tool_search for \"versta_page\" shows the tool."

// Capabilities belong to the current ACP connection. After a restart the
// replacement process may be a different version, even for a resumed chat.
func (s *Server) uiSystemPrompt(ag *acp.AgentProcess) *acp.SystemPrompt {
	s.agentMu.Lock()
	tools := s.agent == ag && supportsUITools(s.agentInfo)
	s.agentMu.Unlock()
	text := panelInstructions(tools)
	return &acp.SystemPrompt{Mode: "append", Content: []acp.ContentBlock{acp.TextBlock(text + pageToolNote)}}
}

func supportsUITools(info *acp.InitializeResponse) bool {
	if info == nil || info.Capabilities == nil {
		return false
	}
	meta, _ := info.Capabilities.Meta[OgmaMetaKey].(map[string]any)
	return meta["intelligentUI"] == float64(1)
}

// uiArgs are the arguments that give a CLI the instructions; none when the
// user's own arguments use the same one.
func uiArgs(user []string) []string {
	const flag = "--append-system-prompt"
	if slices.ContainsFunc(user, func(a string) bool { return strings.HasPrefix(a, flag) }) {
		return nil
	}
	return []string{flag, panelInstructions(false)}
}

// uiNote is the instructions as a part of their own beside the prompt, which
// stays the user's: agents name a session or a goal by it. "" when they are
// neither due nor asked for, or would become a command's arguments.
func uiNote(text string, due bool) string {
	if strings.TrimSpace(text) == "" || strings.HasPrefix(text, "/") || !due && !wantsUI.MatchString(text) {
		return ""
	}
	return "[" + panelInstructions(false) + "]"
}

// uiDue reports whether an external agent has yet to read the instructions.
// It is asked before the turn that is about to start is recorded.
func (s *Server) uiDue(ctx context.Context, id string) bool {
	if x, err := s.host.Session(ctx, id); err != nil || x.Engine == "" {
		return false
	} else if x.RemoteID == "" {
		return true
	}
	last, err := s.opts.Store.EventsBefore(ctx, id, math.MaxInt64, 1, proto.EventCompaction)
	if err != nil || len(last) == 0 {
		return false
	}
	asked, err := s.opts.Store.EventsBefore(ctx, id, math.MaxInt64, 1, proto.EventMessage)
	return err == nil && !after(asked, last)
}

// after reports whether a's event came later than b's.
func after(a, b []store.Event) bool { return len(a) > 0 && a[0].Seq > b[0].Seq }
