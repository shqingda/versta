package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// menuItems lists the items of the menus drawn in the window, as
// Tester.Menu listed the system's.
func menuItems(tt *ui.Tester) []string {
	var out []string
	for _, n := range tt.AccessAll() {
		switch n.Role {
		case ui.RoleMenuItem, ui.RoleMenuItemCheckBox, ui.RoleMenuItemRadio:
			out = append(out, n.Name)
		}
	}
	return out
}

// chooseMenu chooses the drawn menu's item at path, the submenus' labels
// first, as Tester.ChooseMenuItem chose the system menu's.
func chooseMenu(tt *ui.Tester, path ...string) error {
	if len(menuItems(tt)) == 0 {
		if err := tt.ChooseMenuItem(path...); err == nil {
			return nil
		}
		return fmt.Errorf("ui: no menu shows")
	}
	for _, label := range path {
		info, ok := tt.AccessByRole(ui.RoleMenuItem, label)
		if !ok {
			info, ok = tt.AccessByRole(ui.RoleMenuItemRadio, label)
		}
		if !ok {
			info, ok = tt.AccessByRole(ui.RoleMenuItemCheckBox, label)
		}
		if !ok {
			return fmt.Errorf("ui: no menu item %q in %q", label, menuItems(tt))
		}
		if info.Disabled {
			return fmt.Errorf("ui: menu item %q is disabled", label)
		}
		r := info.Bounds
		tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
		tt.Frame()
	}
	return nil
}
