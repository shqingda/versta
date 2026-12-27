package view

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"

	"github.com/shqingda/versta/proto"
)

// 设置：账号、扩展和浏览数据。

// OpenSettings shows the settings over the window and reads what they show.
func (v *Versta) OpenSettings() error {
	return v.openSettingsPane("engines")
}

// OpenExtensions shows the settings at the MCP servers.
func (v *Versta) OpenExtensions() error {
	return v.openSettingsPane("ext")
}

// CloseSettings closes the settings.
func (v *Versta) CloseSettings() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.showSettings(false) })
}

func (v *Versta) openSettingsPane(pane string) error {
	err := v.s.act(func() ([]proto.Command, error) {
		v.s.pal = palette{}
		n := v.s.prefs.navigation + 1
		cmds, err := v.s.showSettings(true)
		v.s.prefs.pane, v.s.prefs.navigation = pane, n
		return cmds, err
	})
	if h, ok := v.s.host.(interface{ ShowMain() }); ok {
		h.ShowMain() // the menu asks for them with the window closed too
	}
	return err
}

// UpdateSettings changes the settings of new sessions.
func (v *Versta) UpdateSettings(p SettingsPatch) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.updateSettings(p) })
}

// SignOut signs the account id out.
func (v *Versta) SignOut(id string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.Logout(id) })
}

// TrustMCP lets the project's MCP server name run, or stops it.
func (v *Versta) TrustMCP(name string, trust bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.TrustMCP(name, trust) })
}

// RemoveMCP removes the MCP server name, the project's or the user's.
func (v *Versta) RemoveMCP(name string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RemoveMCP(name, project) })
}

// TrustHook lets a hook of the project run, named by what its row shows.
func (v *Versta) TrustHook(event, matcher, command string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.TrustHook(event, matcher, command) })
}

// ToggleSkill turns the skill name on or off.
func (v *Versta) ToggleSkill(name string, enabled bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.ToggleSkill(name, enabled) })
}

// Login adds an account from provider: with key when it is not "", else
// by its sign-in method, device asking for a code to enter elsewhere. It
// returns once the sign-in has begun; the settings' SignIn follows it.
func (v *Versta) Login(provider, method, key string, device bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.login(provider, method, key, device) })
}

// CancelLogin gives up the sign-in under way.
func (v *Versta) CancelLogin() error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.CancelLogin() })
}

// OpenLink opens a web address in the default browser: where an API key is
// made, or a sign-in page to open again.
func (v *Versta) OpenLink(url string) error { return openLink(url) }

// ChooseDownloads asks for the folder the browser saves files to.
func (v *Versta) ChooseDownloads(ctx context.Context) error {
	if v.s.host == nil {
		return nil
	}
	dir, err := v.s.host.ChooseFolder(ctx)
	if err != nil || dir == "" {
		return err
	}
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveBrowsing(&dir, false) })
}

// ClearBrowsing deletes what sites stored in the browser and closes its tabs.
func (v *Versta) ClearBrowsing() error {
	b, ok := v.s.host.(Browsing)
	if !ok {
		return errors.New("this app keeps no browser data")
	}
	if err := b.ClearBrowsingData(); err != nil {
		return err
	}
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveBrowsing(nil, true) })
}

// AddMCP adds an MCP server: target is an http(s) address, or a command
// and its arguments.
func (v *Versta) AddMCP(name, target string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.addMCP(name, target, project) })
}

// SaveHook adds a hook (id "") or changes the one id names; an empty
// command removes it.
func (v *Versta) SaveHook(id, event, matcher, command string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.saveHook(id, event, matcher, command, project) })
}

// InstallPlugin installs a plugin from source: a folder, a git address or
// a GitHub owner/name.
func (v *Versta) InstallPlugin(source string, project bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.InstallPlugin(strings.TrimSpace(source), project) })
}

// TogglePlugin turns a plugin on or off.
func (v *Versta) TogglePlugin(name string, enabled bool) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.TogglePlugin(name, enabled) })
}

// DaemonControl is optionally implemented by the desktop host to restart the
// app (applying a BackgroundDaemon mode switch) or shut down the daemon cleanly.
type DaemonControl interface {
	RestartApp() error
	QuitDaemon() error
}

// RestartApp relaunches Versta so a changed background daemon mode takes effect.
func (v *Versta) RestartApp() error {
	if dc, ok := v.s.host.(DaemonControl); ok {
		return dc.RestartApp()
	}
	return errors.New("restart is unavailable in this environment")
}

// versionKeeper is a host that keeps the version of the app that the last
// update replaced.
type versionKeeper interface {
	PreviousVersion() string
	GoBack() error
}

// GoBack restarts Versta as the version PreviousVersion names.
func (v *Versta) GoBack() error {
	if h, ok := v.s.host.(versionKeeper); ok {
		return h.GoBack()
	}
	return errNoRequest
}

// QuitDaemon shuts down the standalone background daemon and its managed
// subprocesses cleanly (reporting residue on timeout, never faking success).
func (v *Versta) QuitDaemon() error {
	if dc, ok := v.s.host.(DaemonControl); ok {
		return dc.QuitDaemon()
	}
	return errors.New("daemon control is unavailable in this environment")
}

// RemovePlugin uninstalls a plugin.
func (v *Versta) RemovePlugin(name string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RemovePlugin(name) })
}

// RetryMCP connects to an MCP server that failed again.
func (v *Versta) RetryMCP(name string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.RetryMCP(name) })
}

// LoginMCP signs in to a remote MCP server in the browser.
func (v *Versta) LoginMCP(name string) error {
	return v.s.act(func() ([]proto.Command, error) { return v.s.c.LoginMCP(name) })
}

// ShowProtocolLogs opens the protocol logs' folder in Finder.
func (v *Versta) ShowProtocolLogs() error {
	var dir string
	v.s.call(func() { dir = v.s.protocolLogDir })
	if dir == "" {
		return errNoRequest
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return exec.Command("open", dir).Start()
}

// SetProtocolLogDir says where the protocol logs are kept.
func (s *Store) SetProtocolLogDir(dir string) { s.protocolLogDir = dir }

// SetOutgoingDir says where the ids of commands on their way are kept, for the
// next start to look up. One process at a time may keep them in a folder.
func (s *Store) SetOutgoingDir(dir string) { s.outgoing.dir = dir }
