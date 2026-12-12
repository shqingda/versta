package session

import (
	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/host/mcp"
)

// The tests written before these moved to host call them by their old names.

var prefix = host.CommandPrefix

func (m *Manager) pluginMCPEntries(cwd string) []mcp.Entry { return m.PluginMCPEntries(cwd) }
