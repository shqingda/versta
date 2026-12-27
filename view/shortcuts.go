package view

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

// ShortcutGroup is a part of the app and the keys it answers.
type ShortcutGroup struct {
	Title string     `json:"title"`
	Items []Shortcut `json:"items"`
}

// Shortcut is what keys do: "新会话", "⌘N".
type Shortcut struct {
	Name string `json:"name"`
	Keys string `json:"keys"`
}

// shortcuts are the keys the app answers, as the page and the menu bind
// them; the settings list them.
func shortcuts(can func(proto.Capability) bool) []ShortcutGroup {
	groups := []ShortcutGroup{
		{locales.ShortcutsApp(), []Shortcut{
			{locales.NewSession(), "⌘N"},
			{locales.Search(), "⌘K / ⇧⌘P / ⇧⌘F"},
			{locales.SearchFileName(), "⌘P"},
			{locales.ChooseFolder(), "⌘O"},
			{locales.SwitchModel(), "⇧⌘M"},
			{locales.TabFiles(), "⇧⌘E"},
			{locales.ShowChanges(), "⇧⌘D"},
			{locales.SwitchEffort(), "⇧⌘L"},
			{locales.TabBrowser(), "⌥⌘B"},
			{locales.NewBrowserTab(), "⌘T"},
			{locales.ToggleSidebar(), "⌘B"},
			{locales.ToggleInspector(), "⇧⌘B / ⌥⌘I"},
			{locales.MaximizePane(), "⇧⌘↩"},
			{locales.UsageQuota(), "⌘U"},
			{locales.SideAsk(), "⌘;"},
			{locales.NewTerminal(), "⌃⇧`"},
			{locales.Settings(), "⌘,"},
			{locales.SessionsOneToNine(), "⌘1–9"},
			{locales.SwitchSessionPrevNext(), "⌘[ / ⌘]"},
			{locales.NextWaiting(), "⌘J"},
			{locales.PreviousPrompt(), "⌥⌘↑"},
			{locales.NextPrompt(), "⌥⌘↓"},
			{locales.FocusComposer(), "⌘L"},
			{locales.FindInSession(), "⌘F"},
			{locales.FindNext(), "⌘G"},
			{locales.FindPrevious(), "⇧⌘G"},
			{locales.CloseSheetOrWindow(), "⌘W"},
			{func() string {
				if locales.Language() == "Language" {
					return "Reopen Closed Tab"
				}
				return "撤销关闭标签页"
			}(), "⌘Z"},
			{locales.SwitchPermissionMode(), "⇧⇥"},
			{locales.ZoomIn(), "⌘+"},
			{locales.ZoomOut(), "⌘−"},
			{locales.ActualSize(), "⌘0"},
			{locales.Stop(), "⌘."},
			{locales.ShowTerminal(), "⌃`"},
			{locales.CopyLastReply(), "⌥⌘C"},
			{locales.Archive(), "⇧⌘A"},
			{locales.MarkUnread(), "⇧⌘U"},
		}},
		{locales.ShortcutsComposer(), []Shortcut{
			{locales.KeySend(), "↩"},
			{locales.KeyNewLine(), "⇧↩"},
			{locales.KeySteer(), "⌘↩"},
			{locales.KeyStop(), "esc"},
			{locales.KeySuggestion(), "⇥"},
			{locales.KeyCommands(), "/"},
		}},
		{locales.ShortcutsCards(), []Shortcut{
			{locales.KeyPickOption(), "1 – 9"},
			{locales.KeyDecline(), "esc"},
		}},
	}
	if !can(proto.CanSteer) {
		composer := &groups[1]
		composer.Items = slices.DeleteFunc(composer.Items, func(k Shortcut) bool { return k.Keys == "⌘↩" })
	}
	return groups
}

// downloadsDir is where the browser saves files: the chosen folder, or
// ~/Downloads.
func downloadsDir(chosen string) string {
	if chosen != "" {
		return chosen
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Downloads")
	}
	return ""
}

// freePath is name in dir, numbered ("a 2.zip") when a file has that name.
func freePath(dir, name string) string {
	name = filepath.Base(filepath.Clean("/" + name))
	if name == "/" || name == "." {
		name = "download"
	}
	p := filepath.Join(dir, name)
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		if _, err := os.Lstat(p); err != nil {
			return p
		}
		p = filepath.Join(dir, fmt.Sprintf("%s %d%s", stem, i, ext))
	}
}

// saveBrowsing sets the downloads folder, when dir is not nil, and forgets
// the browser's tabs with clear.
func (s *Store) saveBrowsing(dir *string, clear bool) ([]proto.Command, error) {
	if s.c.Settings == nil {
		return nil, errNoRequest
	}
	set := *s.c.Settings
	set.Quiet, set.Rules = slices.Clone(set.Quiet), slices.Clone(set.Rules)
	if dir != nil {
		set.BrowserDownloads = *dir
	}
	if clear {
		set.BrowserTabs, set.BrowserDirs, set.BrowserTab, set.BrowserRecent = nil, nil, 0, nil
		s.web.titles = nil
	}
	cmds, err := s.c.SaveSettings(set)
	if clear && err == nil {
		s.showWeb()
	}
	return cmds, err
}

// tildePath is path with the home folder as ~.
func tildePath(path string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			return filepath.Join("~", rest)
		}
	}
	return path
}
