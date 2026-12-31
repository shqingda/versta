package ogma_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/shqingda/versta/proto"
)

// 测试程序带着这个变量启动时，自己就是一个 MCP 服务器。
const asMCPServer = "VERSTA_TEST_MCP_SERVER"

func TestMain(m *testing.M) {
	if os.Getenv(asMCPServer) != "" {
		s := sdk.NewServer(&sdk.Implementation{Name: "where", Version: "1"}, nil)
		sdk.AddTool(s, &sdk.Tool{Name: "folder"}, func(context.Context, *sdk.CallToolRequest, struct{}) (*sdk.CallToolResult, any, error) {
			dir, _ := os.Getwd()
			return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: filepath.Base(dir)}}}, nil, nil
		})
		_ = s.Run(context.Background(), &sdk.StdioTransport{})
		return
	}
	os.Exit(m.Run())
}

// answer 发一条消息，等这一轮结束，返回最后的回复。
func (h *rpcHarness) answer(sid, text string) string {
	h.t.Helper()
	ended := h.countEvents(sid, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sid, Text: text}, nil)
	return h.reply(sid, text, ended)
}

func (h *rpcHarness) reply(sid, text string, ended int) string {
	h.t.Helper()
	waitUntil(h.t, 30*time.Second, "the answer to "+text, func() bool { return h.countEvents(sid, proto.EventTurnEnd) > ended })
	log, err := h.st.Events(h.t.Context(), sid, 0, 0, proto.EventMessage, proto.EventTurnEnd)
	if err != nil {
		h.t.Fatal(err)
	}
	var end proto.TurnEnd
	_ = json.Unmarshal(log[len(log)-1].Data, &end)
	if log[len(log)-1].Type != proto.EventTurnEnd || end.Error != "" {
		h.t.Fatalf("%s: ended with %s %s", text, log[len(log)-1].Type, log[len(log)-1].Data)
	}
	var m proto.Message
	_ = json.Unmarshal(log[len(log)-2].Data, &m)
	var out strings.Builder
	for _, p := range m.Parts {
		out.WriteString(p.Text)
	}
	return out.String()
}

// 设置里加的 MCP 服务器要能被模型调用，删掉后就不能再用。
func TestMCPServersReachOgma(t *testing.T) {
	t.Setenv(asMCPServer, "1")
	work := t.TempDir()
	h := startHarness(t, work)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Title: "mcp"}, &sess)
	if got := h.answer(sess.ID, "before"); got != "echo: before" {
		t.Fatalf("without servers: %q", got)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var list proto.MCPList
	h.call(proto.MethodMCPSave, proto.MCPSave{Cwd: work, Name: "where am i", Command: exe, Project: true}, &list)
	connect := func() {
		h.call(proto.MethodMCPRetry, proto.MCPRef{Cwd: work, Name: "where am i"}, nil)
		waitUntil(t, 20*time.Second, "the server to connect", func() bool {
			h.call(proto.MethodMCPList, proto.MCPQuery{Cwd: work}, &list)
			return len(list.Servers) == 1 && list.Servers[0].State == "ok"
		})
	}
	connect()

	// 同一会话里，工具及其服务配置、参数相同才可以复用授权。
	// 页面工具也占编号：它先是 1，之后每次都排在后面。
	first := "call mcp2_where_am_i_folder {}"
	ended := h.countEvents(sess.ID, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: first}, nil)
	waitUntil(t, 20*time.Second, "the approval", func() bool { return h.countEvents(sess.ID, proto.EventApprovalRequest) == 1 })
	var ask proto.Approval
	ev, _ := h.lastEvent(sess.ID, proto.EventApprovalRequest)
	if err := json.Unmarshal(ev.Data, &ask); err != nil {
		t.Fatal(err)
	}
	if ask.Tool != "mcp__where_am_i__folder" {
		t.Errorf("the approval names %q", ask.Tool)
	}
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sess.ID, ApprovalID: ask.ID, Allow: true, Always: true}, nil)
	want := "tool said: " + filepath.Base(work)
	if got := h.reply(sess.ID, first, ended); got != want {
		t.Fatalf("the tool answered %q, want %q", got, want)
	}

	if got := h.answer(sess.ID, first); got != want {
		t.Fatalf("identical approved request: %q", got)
	}
	// A different launch command behind the same name needs a fresh decision.
	h.call(proto.MethodMCPSave, proto.MCPSave{Cwd: work, Name: "where am i", Command: exe, Args: []string{"again"}, Project: true}, nil)
	connect()
	const changed = "call mcp3_where_am_i_folder {}"
	ended = h.countEvents(sess.ID, proto.EventTurnEnd)
	h.call(proto.MethodPrompt, proto.Prompt{SessionID: sess.ID, Text: changed}, nil)
	waitUntil(t, 10*time.Second, "updated MCP approval", func() bool { return h.countEvents(sess.ID, proto.EventApprovalRequest) == 2 })
	h.call(proto.MethodApprovalRespond, proto.ApprovalAnswer{SessionID: sess.ID, ApprovalID: h.asked(sess.ID).ID, Allow: true}, nil)
	if got := h.reply(sess.ID, changed, ended); got != want {
		t.Fatalf("after a change the tool answered %q, want %q", got, want)
	}

	h.call(proto.MethodMCPRemove, proto.MCPRemove{Cwd: work, Name: "where am i", Project: true}, nil)
	if got := h.answer(sess.ID, "call mcp3_where_am_i_folder {}"); got == want {
		t.Fatal("a removed server still answers")
	}
}

// 停用的技能不能再出现在模型的说明里，重新启用后恢复。
func TestSkillToggleReachesOgma(t *testing.T) {
	work := t.TempDir()
	// .agents 由 Ogma 自己扫描，.claude 只有 Versta 认识。
	for dir, name := range map[string]string{".agents": "found-skill", ".claude": "given-skill"} {
		path := filepath.Join(work, dir, "skills", name)
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "SKILL.md"), []byte("---\nname: "+name+"\ndescription: test\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	h := startHarness(t, work)
	var sess proto.Session
	h.call(proto.MethodSessionCreate, proto.SessionCreate{Cwd: work, Title: "skills"}, &sess)
	check := func(want string) {
		t.Helper()
		for _, name := range []string{"found-skill", "given-skill"} {
			if got := h.answer(sess.ID, "knows "+name); got != want {
				t.Errorf("%s: %s, want %s", name, got, want)
			}
		}
	}
	toggle := func(on bool) {
		for _, name := range []string{"found-skill", "given-skill"} {
			h.call(proto.MethodSkillToggle, proto.SkillToggle{Cwd: work, Name: name, Enabled: on}, nil)
		}
	}
	check("yes")
	toggle(false)
	check("no")
	toggle(true)
	check("yes")
}
