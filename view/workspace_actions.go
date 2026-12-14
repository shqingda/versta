package view

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/shqingda/versta/host"
	"github.com/shqingda/versta/proto"
)

// OpenApp describes a macOS editor or terminal detected on the machine.
type OpenApp struct {
	Name string `json:"name"`
	App  string `json:"app"`
	Kind string `json:"kind"` // "editor" or "terminal"
}

var (
	openAppsOnce sync.Once
	openAppsList []OpenApp
)

func installedOpenApps() []OpenApp {
	openAppsOnce.Do(func() {
		home, _ := os.UserHomeDir()
		dirs := []string{
			"/Applications",
			filepath.Join(home, "Applications"),
			"/System/Applications",
			"/System/Applications/Utilities",
		}
		candidates := []OpenApp{
			{Name: "Cursor", App: "Cursor", Kind: "editor"},
			{Name: "VS Code", App: "Visual Studio Code", Kind: "editor"},
			{Name: "Zed", App: "Zed", Kind: "editor"},
			{Name: "Xcode", App: "Xcode", Kind: "editor"},
			{Name: "Windsurf", App: "Windsurf", Kind: "editor"},
			{Name: "Antigravity", App: "Antigravity", Kind: "editor"},
			{Name: "Sublime Text", App: "Sublime Text", Kind: "editor"},
			{Name: "GoLand", App: "GoLand", Kind: "editor"},
			{Name: "WebStorm", App: "WebStorm", Kind: "editor"},
			{Name: "IntelliJ IDEA", App: "IntelliJ IDEA", Kind: "editor"},
			{Name: "Ghostty", App: "Ghostty", Kind: "terminal"},
			{Name: "iTerm2", App: "iTerm", Kind: "terminal"},
			{Name: "Warp", App: "Warp", Kind: "terminal"},
			{Name: "Terminal", App: "Terminal", Kind: "terminal"},
		}
		for _, c := range candidates {
			for _, dir := range dirs {
				if dir == "" {
					continue
				}
				if fi, err := os.Stat(filepath.Join(dir, c.App+".app")); err == nil && fi.IsDir() {
					openAppsList = append(openAppsList, c)
					break
				}
			}
		}
	})
	return openAppsList
}

func (s *Store) resolveWorkspacePath(rel string) (string, error) {
	root := s.c.Cwd
	if s.c.Current != nil && s.c.Current.Cwd != "" {
		root = s.c.Current.Cwd
	}
	if root == "" {
		return "", errNoSession
	}
	clean := filepath.Clean(rel)
	if clean == "." || clean == "" {
		return root, nil
	}
	target := clean
	if !filepath.IsAbs(target) {
		target = filepath.Join(root, clean)
	}
	r, err := filepath.Rel(root, target)
	if err != nil || strings.HasPrefix(r, "..") {
		return "", errors.New("path outside workspace")
	}
	return target, nil
}

// RevealInFinder reveals relPath inside macOS Finder (`open -R`).
func (v *Versta) RevealInFinder(relPath string) error {
	var target string
	var err error
	v.s.call(func() { target, err = v.s.resolveWorkspacePath(relPath) })
	if err != nil {
		return err
	}
	return exec.Command("open", "-R", target).Start()
}

// OpenWithApp opens relPath with a chosen macOS application (`open -a`).
func (v *Versta) OpenWithApp(relPath, appName string) error {
	var target string
	var err error
	v.s.call(func() { target, err = v.s.resolveWorkspacePath(relPath) })
	if err != nil {
		return err
	}
	appName = strings.TrimSpace(appName)
	if appName == "" {
		return exec.Command("open", target).Start()
	}
	switch appName {
	case "Terminal", "iTerm", "Ghostty", "Warp":
		if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
			target = filepath.Dir(target)
		}
	}
	return exec.Command("open", "-a", appName, target).Start()
}

// OpenTerminalIn opens a new built-in terminal tab rooted at relDir.
func (v *Versta) OpenTerminalIn(relDir string) error {
	return v.s.act(func() ([]proto.Command, error) {
		target, err := v.s.resolveWorkspacePath(relDir)
		if err != nil {
			return nil, err
		}
		if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
			target = filepath.Dir(target)
		}
		v.s.insp.open, v.s.insp.tab = true, TabTerminal
		if err := v.s.terminalAction("new", ""); err != nil {
			return nil, err
		}
		return nil, nil
	})
}

// SaveFileCopy copies a workspace file (such as a previewed image) into a
// user-chosen folder.
func (v *Versta) SaveFileCopy(ctx context.Context, relPath string) (string, error) {
	if v.s.host == nil {
		return "", errNoRequest
	}
	var src string
	var err error
	v.s.call(func() { src, err = v.s.resolveWorkspacePath(relPath) })
	if err != nil {
		return "", err
	}
	dir, err := v.s.host.ChooseFolder(ctx)
	if err != nil || dir == "" {
		return "", err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(dir, filepath.Base(src))
	if err := os.WriteFile(dst, data, 0o600); err != nil {
		return "", err
	}
	return dst, nil
}

// CreateSkill writes a SKILL.md file under the project or user skills folder.
func (v *Versta) CreateSkill(project bool, name, body string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, `/\..`) {
		return errors.New("invalid skill name")
	}
	var root string
	v.s.call(func() {
		if v.s.c.Current != nil {
			root = v.s.c.Current.Cwd
		}
	})
	var base string
	if project {
		if root == "" {
			return errNoSession
		}
		base = filepath.Join(root, ".versta", "skills", name)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		base = filepath.Join(home, ".versta", "skills", name)
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(base, "SKILL.md"), []byte(body), 0o600)
}

// RemoveSkill deletes a skill directory under the project or user skills folder.
func (v *Versta) RemoveSkill(project bool, name string) error {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, `/\..`) {
		return errors.New("invalid skill name")
	}
	var root string
	v.s.call(func() {
		if v.s.c.Current != nil {
			root = v.s.c.Current.Cwd
		}
	})
	var target string
	if project {
		if root == "" {
			return errNoSession
		}
		target = filepath.Join(root, ".versta", "skills", name)
	} else {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		target = filepath.Join(home, ".versta", "skills", name)
	}
	return os.RemoveAll(target)
}

func (v *Versta) DiscoverLSP() []host.LSPServer { return host.DiscoverLSPServers() }

func (v *Versta) RunDiagnostics(ctx context.Context) host.DiagnosticResult {
	var cwd string
	v.s.call(func() {
		if v.s.c.Current != nil {
			cwd = v.s.c.Current.Cwd
		}
	})
	if cwd == "" {
		return host.DiagnosticResult{Tool: "none", Success: false, Output: "no active session"}
	}
	return host.RunDiagnostics(ctx, cwd)
}

func (v *Versta) ReadMemory(scope string) (string, error) {
	var cwd string
	v.s.call(func() {
		if v.s.c.Current != nil {
			cwd = v.s.c.Current.Cwd
		}
	})
	return host.ReadMemory(scope, cwd)
}

func (v *Versta) WriteMemory(scope, content string) error {
	var cwd string
	v.s.call(func() {
		if v.s.c.Current != nil {
			cwd = v.s.c.Current.Cwd
		}
	})
	return host.WriteMemory(scope, cwd, content)
}

func (v *Versta) SaveFormatters(rules []proto.FormatterInfo) error {
	var cwd string
	v.s.call(func() {
		if v.s.c.Current != nil {
			cwd = v.s.c.Current.Cwd
		}
	})
	return host.SaveProjectFormatters(cwd, rules)
}
