package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/shqingda/versta/proto"
)

// 项目插件带来的 MCP 服务器和 .mcp.json 里的一样，要用户启用后才运行。
func TestTrustPluginMCPServer(t *testing.T) {
	ctx := t.Context()
	h, _ := hooksHost(t)
	h.UseMCP(filepath.Join(t.TempDir(), "mcp.json"))
	defer h.MCP.Close()
	cwd := t.TempDir()
	dir := filepath.Join(cwd, ".versta", "plugins", "p")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(`{"name":"p","mcpServers":{"tool":{"command":"/usr/bin/false"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	state := func(l proto.MCPList, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if len(l.Servers) != 1 || l.Servers[0].Name != "tool" {
			t.Fatalf("servers %+v", l.Servers)
		}
		return l.Servers[0].State
	}
	if got := state(h.MCPList(ctx, proto.MCPQuery{Cwd: cwd})); got != "untrusted" {
		t.Fatalf("at first it is %s", got)
	}
	if got := state(h.MCPTrust(ctx, proto.MCPTrust{Cwd: cwd, Name: "tool", Trust: true})); got == "untrusted" {
		t.Error("trusting it changed nothing")
	}
	if got := state(h.MCPTrust(ctx, proto.MCPTrust{Cwd: cwd, Name: "tool"})); got != "untrusted" {
		t.Errorf("no longer trusted, it is %s", got)
	}
}
