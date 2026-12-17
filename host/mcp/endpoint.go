package mcp

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

// Endpoint 是交给智能体去连接的服务器：变量已经展开，命令是绝对路径。
// Command 和 URL 只有一个不为空。
type Endpoint struct {
	Name    string
	Command string
	Args    []string
	Env     []string // KEY=VALUE
	URL     string
	Headers map[string]string
}

// Endpoints 列出 cwd 里可以用的服务器，项目自带的要先得到信任。
//
// Hub 自己也会连接它们，但只用来显示状态和登录。真正调用工具的是智能体，
// 所以这里的展开规则、环境和工作目录要和 dial 一致，否则会出现
// 设置里显示正常、模型却用不了的情况。
func (h *Hub) Endpoints(cwd string) []Endpoint {
	// 有一个配置文件读不出来时，其余的照常使用，错误由 Status 显示。
	entries, _ := h.entries(cwd)
	var out []Endpoint
	for _, e := range entries {
		c := h.existing(cwd, e)
		if c == nil {
			continue
		}
		select {
		case <-c.ready:
			if c.err != nil {
				continue
			}
		default:
			continue
		}
		s := e.Server
		switch {
		case s.Command != "":
			dir, _ := os.UserHomeDir()
			if e.Project {
				dir = cwd
			}
			command, ok := findCommand(os.ExpandEnv(s.Command), dir)
			if !ok {
				continue
			}
			env := os.Environ()
			for _, k := range sortedKeys(s.Env) {
				env = append(env, k+"="+os.ExpandEnv(s.Env[k]))
			}
			// ACP 不能指定工作目录，用 sh 先切过去再换成服务器进程。
			out = append(out, Endpoint{Name: e.Name, Command: "/bin/sh", Env: env,
				Args: append([]string{"-c", `cd "$1" && shift && exec "$@"`, "sh", dir, command}, expand(s.Args)...)})
		case s.URL != "":
			headers := map[string]string{}
			signed := false
			for k, v := range s.Headers {
				headers[k] = os.ExpandEnv(v)
				signed = signed || strings.EqualFold(k, "Authorization")
			}
			if !signed {
				if src := h.source(tokenKey(e)); src != nil {
					if t, err := src.Token(); err == nil {
						headers["Authorization"] = t.Type() + " " + t.AccessToken
					}
				}
			}
			out = append(out, Endpoint{Name: e.Name, URL: os.ExpandEnv(s.URL), Headers: headers})
		}
	}
	return out
}

// findCommand 按 dial 的方式找命令：没有斜杠的查 PATH，相对路径从 dir 算起。
func findCommand(command, dir string) (string, bool) {
	if strings.Contains(command, "/") && !filepath.IsAbs(command) {
		command = filepath.Join(dir, command)
	}
	path, err := exec.LookPath(command)
	return path, err == nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// tokenContext 给刷新令牌的请求加上时限，免得没有响应的服务器拖住发送。
func tokenContext() context.Context {
	return context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Timeout: 15 * time.Second})
}
