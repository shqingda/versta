package ogma

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/shqingda/acp-go/acp"
	"github.com/shqingda/versta/host/mcp"
)

// 把设置里的 MCP 服务器和技能交给 Ogma。
//
// 设置、信任和登录归 Host，连接服务器、读取技能归 Ogma。每轮开始前比较一次，
// 和上次交出去的不同才发送。这样改设置、装插件、刷新令牌和 Ogma 重启都走
// 同一条路，不用在每个入口通知。回合进行中的改动从下一轮开始生效。

// sentMCP 记录一个 Ogma 会话已经有哪些服务器。
type sentMCP struct {
	session acp.SessionID
	config  string
	names   []string
}

// service binds a remembered MCP grant to the actual endpoint. Ogma's
// connection-local numbering can change on reconnect. A changed executable,
// arguments, credentials or URL must instead require another approval.
func (c sentMCP) service(tool string) string {
	if !strings.HasPrefix(tool, "mcp__") {
		return ""
	}
	var endpoints []mcp.Endpoint
	if json.Unmarshal([]byte(c.config), &endpoints) != nil {
		return ""
	}
	var service string
	for _, ep := range endpoints {
		name := mcpUnclean.ReplaceAllString(ep.Name, "_")
		if strings.HasPrefix(tool, "mcp__"+name+"__") {
			if service != "" {
				return ""
			}
			b, err := json.Marshal(ep)
			if err != nil {
				return ""
			}
			service = string(b)
		}
	}
	return service
}

// sentSkills 记录各目录交出去的技能设置，换了 Ogma 进程就作废。
type sentSkills struct {
	agent *acp.AgentProcess
	byCwd map[string]string
}

func (s *Server) syncResources(ctx context.Context, ag *acp.AgentProcess, ls *liveSession) error {
	x, err := s.host.Session(ctx, ls.verstaID)
	if err != nil {
		return err
	}
	if err := s.syncSkills(ctx, ag, x.Cwd); err != nil {
		return err
	}
	return s.syncMCP(ctx, ag, ls, x.Cwd)
}

func (s *Server) syncSkills(ctx context.Context, ag *acp.AgentProcess, cwd string) error {
	on, off := s.host.SkillDirs(cwd)
	// Ogma 一个工作区最多收 100 个目录。
	skills := map[string]any{"directories": on[:min(len(on), 100)], "disabled": off}
	b, _ := json.Marshal(skills)
	config := string(b)

	s.mu.Lock()
	if s.skills.agent != ag {
		s.skills = sentSkills{agent: ag, byCwd: map[string]string{}}
	}
	same := s.skills.byCwd[cwd] == config
	s.mu.Unlock()
	if same {
		return nil
	}
	// 上一轮刚结束时 Ogma 可能还没放手，和 settle 一样稍等再试。
	var err error
	for try := 0; ; try++ {
		err = ag.CallExtension(ctx, "_ogma/resources/reload", map[string]any{"cwd": cwd, "skills": skills}, nil)
		if err == nil || try == 20 || !busyWith(err) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		return err
	}
	s.mu.Lock()
	if s.skills.agent == ag {
		s.skills.byCwd[cwd] = config
	}
	s.mu.Unlock()
	return nil
}

func (s *Server) syncMCP(ctx context.Context, ag *acp.AgentProcess, ls *liveSession, cwd string) error {
	endpoints := s.withPageTool(s.host.MCP.Endpoints(cwd), ls.verstaID, cwd)
	b, _ := json.Marshal(endpoints)
	next := sentMCP{config: string(b)}
	for _, e := range endpoints {
		next.names = append(next.names, e.Name)
	}

	s.mu.Lock()
	next.session = ls.ogmaID
	sent := ls.mcp
	s.mu.Unlock()
	if sent.session != next.session {
		// 压缩或回退后换了 Ogma 会话，旧会话的服务器进程要停掉。
		if len(sent.names) > 0 {
			_, _ = s.resume(ctx, ag, sent.session, cwd)
		}
		sent = sentMCP{session: next.session, config: "null"}
	}
	if sent.config == next.config {
		return nil
	}

	// resume 会回报一次 idle。此时回合已经登记，不拦下来会被当成回合结束。
	resumed := make(chan struct{})
	s.mu.Lock()
	ls.resumed = resumed
	s.mu.Unlock()
	_, err := s.resume(ctx, ag, next.session, cwd, acpServers(endpoints)...)
	if err == nil {
		select {
		case <-resumed:
		case <-ctx.Done():
			err = ctx.Err()
		case <-time.After(5 * time.Second):
			err = errors.New("ogma: session/resume: no state followed")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ls.resumed == resumed {
		ls.resumed = nil
	}
	if err != nil {
		return err
	}
	ls.mcp = next
	return nil
}

func acpServers(endpoints []mcp.Endpoint) []acp.MCPServer {
	var out []acp.MCPServer
	for _, e := range endpoints {
		if e.URL != "" {
			v := &acp.MCPServerHTTP{Name: e.Name, URL: e.URL}
			for name, value := range e.Headers {
				v.Headers = append(v.Headers, acp.HTTPHeader{Name: name, Value: value})
			}
			out = append(out, acp.MCPServer{Variant: v})
			continue
		}
		v := &acp.MCPServerStdio{Name: e.Name, Command: acp.AbsolutePath(e.Command), Args: e.Args}
		for _, kv := range e.Env {
			if name, value, ok := strings.Cut(kv, "="); ok && name != "" {
				v.Env = append(v.Env, acp.EnvVariable{Name: name, Value: value})
			}
		}
		out = append(out, acp.MCPServer{Variant: v})
	}
	return out
}

var (
	mcpNumbered = regexp.MustCompile(`^mcp\d+_`)
	mcpUnclean  = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
)

// mcpToolName 把 Ogma 的 mcp3_服务器_工具 换成固定的 mcp__服务器__工具。
// Ogma 的编号每次 resume 都会变，不换掉，“始终允许”的规则下次就对不上了。
func mcpToolName(name string, servers []string) string {
	prefix := mcpNumbered.FindString(name)
	if prefix == "" {
		return name
	}
	rest, best := name[len(prefix):], ""
	for _, server := range servers {
		if clean := mcpUnclean.ReplaceAllString(server, "_"); strings.HasPrefix(rest, clean+"_") && len(clean) > len(best) {
			best = clean
		}
	}
	if best == "" {
		return name
	}
	return "mcp__" + best + "__" + rest[len(best)+1:]
}
