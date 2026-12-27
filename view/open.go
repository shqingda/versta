package view

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/shqingda/versta/client"
)

// editor is an app a folder can be opened in.
type editor struct{ label, app string }

// editors are the editors looked for, the first installed one used.
var editors = []editor{
	{"VS Code", "Visual Studio Code"},
	{"Cursor", "Cursor"},
	{"Zed", "Zed"},
	{"VS Code Insiders", "Visual Studio Code - Insiders"},
	{"Xcode", "Xcode"},
	{"Sublime Text", "Sublime Text"},
}

var (
	installedOnce sync.Once
	installed     map[string]bool
)

// hasApp says whether the Mac has the app; tests replace it.
var hasApp = func(app string) bool {
	installedOnce.Do(func() {
		installed = map[string]bool{}
		roots := []string{"/Applications", "/System/Applications"}
		if home, err := os.UserHomeDir(); err == nil {
			roots = append(roots, filepath.Join(home, "Applications"))
		}
		for _, e := range editors {
			for _, r := range roots {
				if _, err := os.Stat(filepath.Join(r, e.app+".app")); err == nil {
					installed[e.app] = true
				}
			}
		}
	})
	return installed[app]
}

// preferredEditor is the first editor installed, ok false with none.
func preferredEditor() (editor, bool) {
	for _, e := range editors {
		if hasApp(e.app) {
			return e, true
		}
	}
	return editor{}, false
}

// openFolder opens dir in the preferred editor.
func openFolder(dir string) error {
	e, ok := preferredEditor()
	if !ok || dir == "" {
		return nil
	}
	if out, err := exec.Command("open", "-a", e.app, dir).CombinedOutput(); err != nil {
		return fmt.Errorf("%s", strings.TrimSpace(string(out)))
	}
	return nil
}

// openFile opens a text file in the preferred editor, or the system's.
func openFile(path string) error {
	if _, ok := preferredEditor(); ok {
		return openFolder(path)
	}
	return exec.Command("open", "-t", path).Start()
}

// openLink opens an http(s) address in the default browser.
func openLink(u string) error {
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return fmt.Errorf("not a web address: %q", u)
	}
	return exec.Command("open", u).Start()
}

// sessionMarkdown is the open session as Markdown: its title, then each
// message, tool line and notice.
func (s *Store) sessionMarkdown() string {
	c := s.c
	var b strings.Builder
	if c.Current != nil {
		fmt.Fprintf(&b, "# %s\n\n", sessionTitle(*c.Current))
	}
	for _, e := range c.Entries {
		switch e.Role {
		case client.User:
			if e.Text != "" {
				fmt.Fprintf(&b, "## User\n\n%s\n\n", e.Text)
			}
		case client.Assistant:
			if e.Text != "" {
				fmt.Fprintf(&b, "## Assistant\n\n%s\n\n", e.Text)
			}
		case client.Tool:
			line := e.Text
			if e.Detail != "" {
				line += " " + e.Detail
			}
			fmt.Fprintf(&b, "- `%s`\n", line)
		case client.Notice:
			if e.Text != "" {
				fmt.Fprintf(&b, "> %s\n\n", e.Text)
			}
		}
	}
	return strings.TrimSpace(b.String()) + "\n"
}
