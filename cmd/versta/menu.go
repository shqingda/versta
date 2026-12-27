package main

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/shqingda/versta/locales"
)

// Send the action to the focused page, which knows about open sheets,
// text input and terminal focus. Actions use the same routing as key events.
var MenuAction = mygo.NewEvent[string]("menuAction")

// PagePressed says that the browser's page was pressed: it lies over the
// window's own, which does not hear of it.
var PagePressed = mygo.NewEvent[bool]("pagePressed")

func actionItem(key, title, accelerator string) *mygo.MenuItem {
	return &mygo.MenuItem{ID: key, Label: title, Accelerator: accelerator, Click: func(_ *mygo.MenuItem, w *mygo.Window) {
		if w == nil && key == "new" && windowHidden.Load() {
			showWindow()
			w = mainWindow.Load()
		}
		if w != nil {
			_ = MenuAction.Emit(w, key)
		}
	}}
}

func sessionMenu() *mygo.MenuItem {
	numbers := &mygo.MenuItem{Label: locales.SessionsOneToNine()}
	for i := 1; i <= 9; i++ {
		n := strconv.Itoa(i)
		numbers.Submenu = append(numbers.Submenu, actionItem(n, n, "CmdOrCtrl+"+n))
	}
	return &mygo.MenuItem{Label: locales.MenuSession(), Submenu: []*mygo.MenuItem{
		actionItem("new", locales.NewSession(), "CmdOrCtrl+N"),
		actionItem("palette", locales.Search(), "CmdOrCtrl+K"),
		mygo.Separator(),
		numbers,
		actionItem("previous", locales.PreviousSession(), "CmdOrCtrl+["),
		actionItem("following", locales.NextSession(), "CmdOrCtrl+]"),
		actionItem("next", locales.NextWaiting(), "CmdOrCtrl+J"),
		mygo.Separator(),
		actionItem("focus", locales.FocusComposer(), "CmdOrCtrl+L"),
		actionItem("find", locales.FindInSession(), "CmdOrCtrl+F"),
		actionItem("find-next", locales.FindNext(), "CmdOrCtrl+G"),
		actionItem("find-previous", locales.FindPrevious(), "CmdOrCtrl+Shift+G"),
		actionItem("prompt-previous", locales.PreviousPrompt(), "CmdOrCtrl+Alt+Up"),
		actionItem("prompt-next", locales.NextPrompt(), "CmdOrCtrl+Alt+Down"),
		actionItem("copy", locales.CopyLastReply(), "CmdOrCtrl+Alt+C"),
		actionItem("permissions", locales.SwitchPermissionMode(), ""),
		actionItem("stop", locales.Stop(), "CmdOrCtrl+."),
		mygo.Separator(),
		actionItem("archive", locales.Archive(), "CmdOrCtrl+Shift+A"),
		actionItem("unread", locales.MarkUnread(), "CmdOrCtrl+Shift+U"),
		actionItem("close", locales.CloseSheetOrWindow(), "CmdOrCtrl+W"),
	}}
}

func displayMenu() *mygo.MenuItem {
	return &mygo.MenuItem{Label: locales.MenuView(), Submenu: []*mygo.MenuItem{
		actionItem("sidebar", locales.ToggleSidebarMenu(), "CmdOrCtrl+B"),
		actionItem("inspector", locales.ToggleInspector(), "CmdOrCtrl+Alt+I"),
		actionItem("terminal", locales.ShowTerminal(), "Ctrl+`"),
		actionItem("findfile", locales.SearchFileName(), "CmdOrCtrl+P"),
		actionItem("folder", locales.ChooseFolder(), "CmdOrCtrl+O"),
		actionItem("model", locales.SwitchModel(), "CmdOrCtrl+Shift+M"),
		actionItem("files", locales.TabFiles(), "CmdOrCtrl+Shift+E"),
		actionItem("changes", locales.ShowChanges(), "CmdOrCtrl+Shift+D"),
		actionItem("palette-search", locales.Search(), "CmdOrCtrl+Shift+F"),
		actionItem("effort", locales.SwitchEffort(), "CmdOrCtrl+Shift+L"),
		actionItem("browser", locales.TabBrowser(), "CmdOrCtrl+Shift+B"),
		actionItem("new-tab", locales.NewBrowserTab(), "CmdOrCtrl+T"),
		mygo.Separator(),
		actionItem("larger", locales.ZoomIn(), "CmdOrCtrl+="),
		actionItem("smaller", locales.ZoomOut(), "CmdOrCtrl+-"),
		actionItem("reset", locales.ActualSize(), "CmdOrCtrl+0"),
		mygo.Separator(),
		{Role: mygo.RoleReload}, {Role: mygo.RoleForceReload}, {Role: mygo.RoleToggleDevTools},
		mygo.Separator(), {Role: mygo.RoleToggleFullScreen},
	}}
}
