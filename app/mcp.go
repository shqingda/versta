package app

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/shqingda/stratum/locales"
	"github.com/shqingda/stratum/proto"
)

type mcpState struct {
	tab              int // 0: MCP & Skills, 1: Hooks, 2: Plugins
	mcpFormOpen      bool
	mcpProject       bool
	mcpName          string
	mcpTarget        string
	skillFormOpen    bool
	skillInstallOpen bool
	skillProject     bool
	skillName        string
	skillDesc        string
	skillBody        string
	skillSource      string
	mcpLogsOpen      map[string]bool
	hookFormOpen     bool
	hookEditing      bool
	hookEditIdx      int
	hookProject      bool
	hookEventIdx     int // 0: PreToolUse, 1: PostToolUse, 2: Stop
	hookMatcher      string
	hookCommand      string
	pluginFormOpen   bool
	pluginProject    bool
	pluginSource     string
}

// extensionsView renders the first-class Extensions destination (MCP, Skills,
// Agents, Hooks, Plugins, Formatters) inside the main rounded stage.
func (a *App) extensionsView() {
	p := a.p
	// TODO(mygo 1.0): .Background(p.Surface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(p.Surface), style.Overflow(style.Clip)).Children(func() {
		ui.Row().Style(style.Height(barHeight), style.NoShrink(true), style.Padding(0, 20), style.Gap(10), style.Align(style.Center)).
			DragWindow().Children(func() {
			sym("puzzle", 18, p.Primary)
			// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.Extensions()).Style(style.FontSize(17), style.FontWeight(600), style.LetterSpacing(-.2), style.TextColor(p.OnSurface), style.SingleLine(true))
			ui.Spacer()
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if a.C.MCPFor != "" {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(home(a.C.MCPFor)).Style(style.Font("monospace"), style.FontSize(11.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(260))
			}
		})
		a.scrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(680), style.MaxWidth(style.Percent(100)), style.AlignSelf(style.Center), style.Padding(20, 28, 52, 28)).Children(func() {
				a.mcpPage()
			})
		})
	})
}

// mcpPage lists the MCP servers, skills, hooks, and plugins of the current session's folder.
func (a *App) mcpPage() {
	p := a.p
	st := &a.mcpUI
	ui.Row().Style(style.Margin(0, 0, 14, 0), style.Align(style.Center)).Children(func() {
		if next, ok := a.m3Segmented("ext-tabs", locales.SettingsMcp(),
			[]string{locales.McpServers(), locales.Agents(), locales.Hooks(), locales.Plugins(), locales.Formatters()}, st.tab); ok {
			st.tab = next
		}
	})
	switch st.tab {
	case 1:
		a.agentsSection()
		return
	case 2:
		a.hooksSection()
		return
	case 3:
		a.pluginsSection()
		return
	case 4:
		a.formattersSection()
		return
	}
	l := a.C.MCP
	ui.Row().Style(style.Margin(6, 0, 8, 2), style.Gap(10), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.McpServers()).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.OnSurface), style.NoShrink(true))
		ui.Spacer()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if a.C.MCPFor != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(home(a.C.MCPFor)).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0))
		}
		// TODO(mygo 1.0): this handler changes a.mcpUI.mcpFormOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.pushButton("mcp-add", locales.AddMcpServer()).OnClick(func() {
			defer a.touch()
			a.mcpUI.mcpFormOpen = !a.mcpUI.mcpFormOpen
		})
	})
	if a.mcpUI.mcpFormOpen {
		a.mcpAddForm()
	}
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if l != nil && l.Error != "" {
		// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.McpConfigError(l.Error)).Style(style.FontSize(12.5), style.TextColor(p.Minus), style.Margin(0, 0, 8, 0)).Selectable()
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case l == nil:
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Reading()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant))
	case len(l.Servers) == 0:
		group(p, func() {
			ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.McpEmpty()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant))
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				a.scrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Radius(10), style.Background(p.SurfaceContainerHigh)).Children(func() {
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(`{"mcpServers": {"github": {"command": "github-mcp-server", "args": ["stdio"]}}}`).
						Style(style.Font("monospace"), style.FontSize(12), style.TextColor(p.OnSurface), style.Padding(8, 12), style.SingleLine(true)).Selectable()
				})
			})
		})
	default:
		group(p, func() {
			for i, s := range l.Servers {
				if i > 0 {
					// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key(fmt.Sprint("mcp-sep:", i)).Style(style.Height(1), style.NoShrink(true), style.Background(p.OutlineVariant))
				}
				a.mcpRow(s)
			}
		})
	}
	note(p, locales.McpNote())

	if l != nil {
		a.skillsSection(l.Skills)
	}
}

func (a *App) mcpAddForm() {
	p := a.p
	st := &a.mcpUI
	ui.Column().Style(style.Margin(0, 0, 10, 0)).Children(func() {
		group(p, func() {
			ui.Column().Style(style.Padding(14), style.Gap(10)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.mcpName in a *ui.Signal and pass it
					// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					a.textInput(&st.mcpName).Placeholder(locales.ServerName()).Label(locales.ServerName()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest), style.Width(150))
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.mcpTarget in a *ui.Signal and pass it
					// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					a.textInput(&st.mcpTarget).Placeholder(locales.CommandOrUrl()).Label(locales.CommandOrUrl()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest), style.Grow(1), style.MinWidth(0))
				})
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					scope := map[bool]int{false: 0, true: 1}[st.mcpProject]
					if next, ok := a.m3Segmented("mcp-scope", locales.McpServers(), []string{locales.Global(), locales.Project()}, scope); ok {
						st.mcpProject = next == 1
					}
					ui.Spacer()
					// TODO(mygo 1.0): this handler changes st.mcpFormOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.button("mcp-form-cancel", locales.Cancel(), "", false).OnClick(func() {
						defer a.touch()
						st.mcpFormOpen = false
					})
					canSave := strings.TrimSpace(st.mcpName) != "" && strings.TrimSpace(st.mcpTarget) != ""
					// TODO(mygo 1.0): this handler changes st.mcpName, st.mcpTarget, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.button("mcp-form-save", locales.Save(), "", true).Disabled(!canSave).OnClick(func() {
						defer a.touch()
						req := parseMCPTarget(st.mcpName, st.mcpTarget, st.mcpProject)
						cmds, err := a.C.SaveMCP(req)
						if a.do(cmds, err); err == nil {
							st.mcpFormOpen, st.mcpName, st.mcpTarget = false, "", ""
						}
					})
				})
			})
		})
	})
}

func parseMCPTarget(name, target string, project bool) proto.MCPSave {
	req := proto.MCPSave{Name: strings.TrimSpace(name), Project: project}
	t := strings.TrimSpace(target)
	if strings.HasPrefix(t, "http://") || strings.HasPrefix(t, "https://") {
		req.URL = t
		return req
	}
	parts := splitCmdWords(t)
	if len(parts) > 0 {
		req.Command = parts[0]
		if len(parts) > 1 {
			req.Args = parts[1:]
		}
	}
	return req
}

func splitCmdWords(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	inWord := false
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
			inWord = true
		case unicode.IsSpace(r):
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out
}

func (a *App) mcpRow(s proto.MCPServer) {
	p := a.p
	ui.Row().Key("mcp:"+s.Name).Style(style.MinHeight(56), style.Padding(8, 12, 8, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(34), style.Height(34), style.Radius(10), style.Background(p.SurfaceContainerHigh), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
			sym(map[bool]string{true: "plug-connected", false: "plug"}[s.State == "ok"], 17, p.OnSurface)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.Name).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true))
				// TODO(mygo 1.0): .TextColor(p.OnSecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.SecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(map[bool]string{true: locales.Project(), false: locales.Global()}[s.Project]).Style(style.FontSize(11), style.FontWeight(500), style.TextColor(p.OnSecondaryContainer), style.Background(p.SecondaryContainer), style.Padding(1, 7), style.Radius(6))
			})
			if s.State == "fail" {
				// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.McpConnectFailed(s.Error)).Style(style.FontSize(12), style.TextColor(p.Minus), style.SingleLine(true), style.Ellipsis("…")).Selectable()
			} else {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(s.Target).Style(style.Font("monospace"), style.FontSize(11.5), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
			}
		})
		switch s.State {
		case "untrusted":
			a.button("mcp-trust:"+s.Name, locales.Enable(), "", true).OnClick(func() {
				defer a.touch()
				a.do(a.C.TrustMCP(s.Name, true))
			})
		case "connecting":
			slot(p, "run")
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.Connecting()).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.NoShrink(true))
		case "ok":
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.ToolCount(len(s.Tools))).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.NoShrink(true)).Tooltip(strings.Join(s.Tools, locales.ListSeparator()))
		}
		// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
		if len(s.Logs) > 0 && a.clicked(a.textButton("mcp-logs:"+s.Name, locales.Logs())) {
			if a.mcpUI.mcpLogsOpen == nil {
				a.mcpUI.mcpLogsOpen = map[string]bool{}
			}
			a.mcpUI.mcpLogsOpen[s.Name] = !a.mcpUI.mcpLogsOpen[s.Name]
		}
		a.iconButton("mcp-menu:"+s.Name, "dots", locales.ItemActions(s.Name)).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
			// TODO(mygo 1.0): this handler changes a.mcpUI.mcpFormOpen, a.mcpUI.mcpName, a.mcpUI.mcpTarget, a.mcpUI.mcpProject, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			m.Item(locales.Edit()).ID("mcp-edit:" + s.Name).OnClick(func() {
				defer a.touch()
				a.mcpUI.mcpFormOpen = true
				a.mcpUI.mcpName = s.Name
				a.mcpUI.mcpTarget = s.Target
				a.mcpUI.mcpProject = s.Project
			})
			if s.Project && s.State != "untrusted" {
				m.Item(locales.Disable()).ID("mcp-untrust:" + s.Name).OnClick(func() {
					defer a.touch()
					a.do(a.C.TrustMCP(s.Name, false))
				})
			}
			m.Separator()
			m.Item(locales.Remove()).ID("mcp-remove:" + s.Name).Danger().OnClick(func() {
				defer a.touch()
				a.do(a.C.RemoveMCP(s.Name, s.Project))
			})
		}), a.menuOptions(nil))
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if len(s.Logs) > 0 && a.mcpUI.mcpLogsOpen[s.Name] {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		a.scrollView().Key("mcp-logs-scroll:"+s.Name).Style(style.MaxHeight(140), style.Margin(0, 12, 10, 14), style.Radius(10), style.Background(p.SurfaceContainerHigh)).Children(func() {
			a.scrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(strings.Join(s.Logs, "\n")).Style(style.Font("monospace"), style.FontSize(11.5), style.LineHeight(1.45), style.TextColor(p.OnSurfaceVariant), style.Padding(8, 10)).Selectable()
			})
		})
	}
}

func (a *App) skillsSection(skills []proto.SkillInfo) {
	p := a.p
	st := &a.mcpUI
	ui.Row().Style(style.Margin(20, 0, 8, 2), style.Gap(8), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Skills()).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.OnSurface), style.NoShrink(true))
		ui.Spacer()
		// TODO(mygo 1.0): this handler changes st.skillInstallOpen, st.skillFormOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.pushButton("skill-install-btn", locales.InstallSkill()).OnClick(func() {
			defer a.touch()
			st.skillInstallOpen = !st.skillInstallOpen
			st.skillFormOpen = false
		})
		a.pushButton("skill-new-btn", locales.NewSkill()).OnClick(func() {
			defer a.touch()
			st.skillFormOpen = !st.skillFormOpen
			st.skillInstallOpen = false
		})
	})
	if st.skillInstallOpen {
		a.skillInstallForm()
	}
	if st.skillFormOpen {
		a.skillNewForm()
	}
	if len(skills) == 0 {
		group(p, func() {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(locales.SkillsEmpty()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant), style.Padding(14))
		})
		return
	}
	group(p, func() {
		for i, sk := range skills {
			if i > 0 {
				// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Key(fmt.Sprint("skill-sep:", i)).Style(style.Height(1), style.NoShrink(true), style.Background(p.OutlineVariant))
			}
			a.skillRow(sk)
		}
	})
}

func (a *App) skillInstallForm() {
	p := a.p
	st := &a.mcpUI
	ui.Column().Style(style.Margin(0, 0, 10, 0)).Children(func() {
		group(p, func() {
			ui.Column().Style(style.Padding(14), style.Gap(10)).Children(func() {
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.skillSource in a *ui.Signal and pass it
				// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				a.textInput(&st.skillSource).Placeholder(locales.SkillSource()).Label(locales.SkillSource()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest))
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					scope := map[bool]int{false: 0, true: 1}[st.skillProject]
					if next, ok := a.m3Segmented("skill-install-scope", locales.Skills(), []string{locales.Global(), locales.Project()}, scope); ok {
						st.skillProject = next == 1
					}
					ui.Spacer()
					// TODO(mygo 1.0): this handler changes st.skillInstallOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.button("skill-install-cancel", locales.Cancel(), "", false).OnClick(func() {
						defer a.touch()
						st.skillInstallOpen = false
					})
					canInstall := strings.TrimSpace(st.skillSource) != ""
					// TODO(mygo 1.0): this handler changes st.skillSource, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.button("skill-install-go", locales.Install(), "", true).Disabled(!canInstall).OnClick(func() {
						defer a.touch()
						cmds, err := a.C.SaveSkill(proto.SkillSave{Project: st.skillProject, Source: st.skillSource})
						if a.do(cmds, err); err == nil {
							st.skillInstallOpen, st.skillSource = false, ""
						}
					})
				})
			})
		})
	})
}

func (a *App) skillNewForm() {
	p := a.p
	st := &a.mcpUI
	ui.Column().Style(style.Margin(0, 0, 10, 0)).Children(func() {
		group(p, func() {
			ui.Column().Style(style.Padding(14), style.Gap(8)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.skillName in a *ui.Signal and pass it
					// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					a.textInput(&st.skillName).Placeholder(locales.SkillName()).Label(locales.SkillName()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest), style.Width(150))
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.skillDesc in a *ui.Signal and pass it
					// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					a.textInput(&st.skillDesc).Placeholder(locales.SkillDesc()).Label(locales.SkillDesc()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.FontSize(13), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest), style.Grow(1), style.MinWidth(0))
				})
				// TODO(mygo 1.0): ui.TextAreaBase takes a signal in 1.0, not a pointer: keep st.skillBody in a *ui.Signal and pass it
				// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				a.textArea(&st.skillBody).Lines(3, 6).Placeholder(locales.SkillBody()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.Padding(10, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest))
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					scope := map[bool]int{false: 0, true: 1}[st.skillProject]
					if next, ok := a.m3Segmented("skill-new-scope", locales.Skills(), []string{locales.Global(), locales.Project()}, scope); ok {
						st.skillProject = next == 1
					}
					ui.Spacer()
					// TODO(mygo 1.0): this handler changes st.skillFormOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.button("skill-new-cancel", locales.Cancel(), "", false).OnClick(func() {
						defer a.touch()
						st.skillFormOpen = false
					})
					canSave := strings.TrimSpace(st.skillName) != "" && strings.TrimSpace(st.skillDesc) != ""
					// TODO(mygo 1.0): this handler changes st.skillName, st.skillDesc, st.skillBody, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.button("skill-new-save", locales.Save(), "", true).Disabled(!canSave).OnClick(func() {
						defer a.touch()
						cmds, err := a.C.SaveSkill(proto.SkillSave{Name: st.skillName, Description: st.skillDesc, Body: st.skillBody, Project: st.skillProject})
						if a.do(cmds, err); err == nil {
							st.skillFormOpen, st.skillName, st.skillDesc, st.skillBody = false, "", "", ""
						}
					})
				})
			})
		})
	})
}

func (a *App) skillRow(sk proto.SkillInfo) {
	p := a.p
	key := "skill-open:" + sk.Name
	open := a.opened[key]
	ui.Column().Key("skill:" + sk.Name).Children(func() {
		ui.Row().Style(style.MinHeight(54), style.Padding(8, 12, 8, 14), style.Gap(12), style.Align(style.Center)).Children(func() {
			row := ui.ButtonBase().Key("skill-toggle-view:"+sk.Name).Style(style.Direction(style.Horizontal), style.Grow(1), style.MinWidth(0), style.Gap(12), style.Align(style.Center), style.Justify(style.Start)).Label(sk.Name).Expanded(open)
			// TODO(mygo 1.0): this handler changes a.opened[key], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			row.OnClick(func() {
				defer a.touch()
				a.opened[key] = !open
			})
			row.Children(func() {
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Box().Style(style.Width(34), style.Height(34), style.Radius(10), style.Background(p.SurfaceContainerHigh), style.Align(style.Center), style.Justify(style.Center), style.NoShrink(true)).Children(func() {
					sym("sparkles", 16, p.OnSurface)
				})
				ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
					ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(sk.Name).Style(style.FontSize(13.5), style.FontWeight(500), style.TextColor(p.OnSurface), style.SingleLine(true))
						// TODO(mygo 1.0): .TextColor(p.OnSecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(p.SecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Text(map[bool]string{true: locales.Project(), false: locales.Global()}[sk.Project]).Style(style.FontSize(11), style.FontWeight(500), style.TextColor(p.OnSecondaryContainer), style.Background(p.SecondaryContainer), style.Padding(1, 7), style.Radius(6))
					})
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(sk.Description).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
				})
			})
			enabled := !sk.Disabled
			// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep enabled in a *ui.Signal and pass it
			// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
			a.switchFor(enabled, sk.Name, func(v bool) { a.do(a.C.ToggleSkill(sk.Name, v)) })
			a.iconButton("skill-menu:"+sk.Name, "dots", locales.ItemActions(sk.Name)).PopoverMenuButton(a.menuBuild(func(m *ui.Menu) {
				m.Item(locales.Remove()).ID("skill-remove:" + sk.Name).Danger().OnClick(func() {
					defer a.touch()
					a.do(a.C.RemoveSkill(sk.Name, sk.Project))
				})
			}), a.menuOptions(nil))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if open && strings.TrimSpace(sk.Body) != "" {
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(strings.TrimSpace(sk.Body)).Style(style.Font("monospace"), style.FontSize(12), style.LineHeight(1.5), style.TextColor(p.OnSurfaceVariant), style.Padding(10, 12), style.Radius(10), style.Background(p.SurfaceContainerHigh), style.Margin(0, 12, 10, 58)).Selectable()
		}
	})
}

func (a *App) hooksSection() {
	p := a.p
	st := &a.mcpUI
	if a.C.Hooks == nil {
		a.quiet(a.C.ReadHooks())
	}
	ui.Row().Style(style.Margin(6, 0, 8, 2), style.Gap(10), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Hooks()).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.OnSurface), style.NoShrink(true))
		ui.Spacer()
		// TODO(mygo 1.0): this handler changes st.hookFormOpen, st.hookEditing, st.hookEditIdx, st.hookEventIdx, st.hookMatcher, st.hookCommand, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.pushButton("hook-add", locales.AddHook()).OnClick(func() {
			defer a.touch()
			if st.hookFormOpen && !st.hookEditing {
				st.hookFormOpen = false
			} else {
				st.hookFormOpen, st.hookEditing, st.hookEditIdx = true, false, -1
				st.hookEventIdx, st.hookMatcher, st.hookCommand = 0, "", ""
			}
		})
	})
	if st.hookFormOpen {
		a.hookAddForm()
	}
	hl := a.C.Hooks
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if hl != nil && hl.Error != "" {
		// TODO(mygo 1.0): .TextColor(p.Minus) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(hl.Error).Style(style.FontSize(12.5), style.TextColor(p.Minus), style.Margin(0, 0, 8, 0)).Selectable()
	}
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case hl == nil:
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Reading()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant))
	case len(hl.Hooks) == 0:
		group(p, func() {
			ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.HooksEmpty()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant))
			})
		})
	default:
		group(p, func() {
			for i, h := range hl.Hooks {
				if i > 0 {
					// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key(fmt.Sprint("hook-sep:", i)).Style(style.Height(1), style.NoShrink(true), style.Background(p.OutlineVariant))
				}
				a.hookRow(i, h)
			}
		})
	}
}

func (a *App) hookAddForm() {
	p := a.p
	st := &a.mcpUI
	events := []string{"PreToolUse", "PostToolUse", "Stop"}
	ui.Column().Style(style.Margin(0, 0, 10, 0)).Children(func() {
		group(p, func() {
			ui.Column().Style(style.Padding(14), style.Gap(10)).Children(func() {
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					if next, ok := a.m3Segmented("hook-event-seg", locales.Hooks(), events, st.hookEventIdx); ok {
						st.hookEventIdx = next
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if st.hookEventIdx < 2 {
						// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.hookMatcher in a *ui.Signal and pass it
						// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						a.textInput(&st.hookMatcher).
							Placeholder(locales.HookMatcher()).Key("hook-matcher").
							Label(locales.HookMatcher()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest), style.Grow(1), style.MinWidth(0))
					} else {
						ui.Spacer()
					}
				})
				// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.hookCommand in a *ui.Signal and pass it
				// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				a.textInput(&st.hookCommand).
					Placeholder(locales.HookCommand()).Key("hook-cmd").
					Label(locales.HookCommand()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest))
				ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
					scope := map[bool]int{false: 0, true: 1}[st.hookProject]
					if next, ok := a.m3Segmented("hook-scope", locales.Hooks(), []string{locales.Global(), locales.Project()}, scope); ok {
						st.hookProject = next == 1
					}
					ui.Spacer()
					// TODO(mygo 1.0): this handler changes st.hookFormOpen, st.hookEditing, st.hookEditIdx, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					a.button("hook-cancel", locales.Cancel(), "", false).OnClick(func() {
						defer a.touch()
						st.hookFormOpen, st.hookEditing, st.hookEditIdx = false, false, -1
					})
					canSave := strings.TrimSpace(st.hookCommand) != ""
					// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
					if a.clicked(a.button("hook-save", locales.Save(), "", true).Disabled(!canSave)) {
						matcher := strings.TrimSpace(st.hookMatcher)
						if st.hookEventIdx == 2 {
							matcher = ""
						}
						entry := proto.HookEntry{
							Event:   events[st.hookEventIdx],
							Matcher: matcher,
							Command: strings.TrimSpace(st.hookCommand),
							Project: st.hookProject,
						}
						var next []proto.HookEntry
						replaced := false
						if a.C.Hooks != nil {
							for i, existing := range a.C.Hooks.Hooks {
								if !existing.Editable {
									continue
								}
								if st.hookEditing && i == st.hookEditIdx {
									if existing.Project == st.hookProject {
										next = append(next, entry)
										replaced = true
									}
									continue
								}
								if existing.Project == st.hookProject {
									next = append(next, existing)
								}
							}
						}
						if !replaced {
							next = append(next, entry)
						}
						a.do(a.C.SaveHooks(st.hookProject, next))
						st.hookFormOpen, st.hookEditing, st.hookEditIdx = false, false, -1
						st.hookMatcher, st.hookCommand = "", ""
					}
				})
			})
		})
	})
}

func (a *App) hookRow(idx int, h proto.HookEntry) {
	p := a.p
	ui.Row().Key(fmt.Sprint("hook:", idx)).Style(style.Padding(10, 14), style.Gap(10), style.Align(style.Center)).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(h.Event).Style(style.FontSize(12.5), style.FontWeight(600), style.TextColor(p.OnSurface))
				if h.Matcher != "" {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text(h.Matcher).Style(style.Font("monospace"), style.FontSize(11.5), style.TextColor(p.OnSurfaceVariant), style.Padding(1, 7), style.Radius(6), style.Background(p.SurfaceContainerHigh))
				}
				// TODO(mygo 1.0): .TextColor(p.OnSecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.SecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(map[bool]string{true: locales.Project(), false: locales.Global()}[h.Project]).
					Style(style.FontSize(11), style.FontWeight(500), style.TextColor(p.OnSecondaryContainer), style.Background(p.SecondaryContainer), style.Padding(1, 7), style.Radius(6))
			})
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(h.Command).Style(style.Font("monospace"), style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
		})
		if h.Editable {
			a.iconButton(fmt.Sprint("hook-edit:", idx), "pencil", locales.Edit()).OnClick(func() {
				defer a.touch()
				st := &a.mcpUI
				st.hookFormOpen, st.hookEditing, st.hookEditIdx = true, true, idx
				st.hookProject, st.hookMatcher, st.hookCommand = h.Project, h.Matcher, h.Command
				switch h.Event {
				case "PostToolUse":
					st.hookEventIdx = 1
				case "Stop":
					st.hookEventIdx = 2
				default:
					st.hookEventIdx = 0
				}
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if a.clicked(a.iconButton(fmt.Sprint("hook-del:", idx), "trash", locales.Delete())) && a.C.Hooks != nil {
				var next []proto.HookEntry
				for i, existing := range a.C.Hooks.Hooks {
					if i != idx && existing.Editable && existing.Project == h.Project {
						next = append(next, existing)
					}
				}
				a.do(a.C.SaveHooks(h.Project, next))
			}
		}
	})
}

func (a *App) pluginsSection() {
	p := a.p
	st := &a.mcpUI
	if a.C.Plugins == nil {
		a.quiet(a.C.ReadPlugins())
	}
	ui.Row().Style(style.Margin(6, 0, 8, 2), style.Gap(10), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Plugins()).Style(style.FontSize(13), style.FontWeight(600), style.TextColor(p.OnSurface), style.NoShrink(true))
		ui.Spacer()
		// TODO(mygo 1.0): this handler changes st.pluginFormOpen, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		a.pushButton("plugin-add", locales.InstallPlugin()).OnClick(func() {
			defer a.touch()
			st.pluginFormOpen = !st.pluginFormOpen
		})
	})
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if st.pluginFormOpen {
		ui.Column().Style(style.Margin(0, 0, 10, 0)).Children(func() {
			group(p, func() {
				ui.Column().Style(style.Padding(14), style.Gap(10)).Children(func() {
					// TODO(mygo 1.0): ui.TextInputBase takes a signal in 1.0, not a pointer: keep st.pluginSource in a *ui.Signal and pass it
					// TODO(mygo 1.0): .PlaceholderColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.PlaceholderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Background(p.SurfaceContainerHighest) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					a.textInput(&st.pluginSource).
						Placeholder(locales.PluginSource()).Key("plugin-src").
						Label(locales.PluginSource()).Style(style.PlaceholderColor(p.OnSurfaceVariant), style.Font("monospace"), style.FontSize(12.5), style.TextColor(p.OnSurface), style.SingleLine(true), style.Height(32), style.Padding(0, 12), style.Radius(10), style.Background(p.SurfaceContainerHighest))
					ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
						scope := map[bool]int{false: 0, true: 1}[st.pluginProject]
						if next, ok := a.m3Segmented("plugin-scope", locales.Plugins(), []string{locales.Global(), locales.Project()}, scope); ok {
							st.pluginProject = next == 1
						}
						ui.Spacer()
						a.button("plugin-cancel", locales.Cancel(), "", false).OnClick(func() {
							defer a.touch()
							st.pluginFormOpen = false
						})
						canSave := strings.TrimSpace(st.pluginSource) != ""
						// TODO(mygo 1.0): this handler changes st.pluginSource, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						a.button("plugin-save", locales.Install(), "", true).Disabled(!canSave).OnClick(func() {
							defer a.touch()
							a.do(a.C.InstallPlugin(strings.TrimSpace(st.pluginSource), st.pluginProject))
							st.pluginFormOpen, st.pluginSource = false, ""
						})
					})
				})
			})
		})
	}
	pl := a.C.Plugins
	// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	switch {
	case pl == nil:
		// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Text(locales.Reading()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant))
	case len(pl.Plugins) == 0:
		group(p, func() {
			ui.Column().Style(style.Padding(16), style.Gap(8)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(locales.PluginsEmpty()).Style(style.FontSize(12.5), style.TextColor(p.OnSurfaceVariant))
			})
		})
	default:
		group(p, func() {
			for i, pk := range pl.Plugins {
				if i > 0 {
					// TODO(mygo 1.0): .Background(p.OutlineVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Key(fmt.Sprint("plug-sep:", i)).Style(style.Height(1), style.NoShrink(true), style.Background(p.OutlineVariant))
				}
				a.pluginRow(pk)
			}
		})
	}
}

func (a *App) pluginRow(pk proto.PluginInfo) {
	p := a.p
	ui.Row().Key("plug:"+pk.Name).Style(style.Padding(10, 14), style.Gap(10), style.Align(style.Center)).Children(func() {
		// TODO(mygo 1.0): .Background(p.SurfaceContainerHigh) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		ui.Box().Style(style.Width(34), style.Height(34), style.Radius(10), style.Background(p.SurfaceContainerHigh), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
			sym("puzzle", 16, p.OnSurface)
		})
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
				// TODO(mygo 1.0): .TextColor(p.OnSurface) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(pk.Name).Style(style.FontSize(13.5), style.FontWeight(600), style.TextColor(p.OnSurface), style.SingleLine(true))
				if pk.Version != "" {
					// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Text("v"+pk.Version).Style(style.FontSize(11), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true))
				}
				// TODO(mygo 1.0): .TextColor(p.OnSecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Background(p.SecondaryContainer) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Text(map[bool]string{true: locales.Project(), false: locales.Global()}[pk.Project]).
					Style(style.FontSize(11), style.FontWeight(500), style.TextColor(p.OnSecondaryContainer), style.Background(p.SecondaryContainer), style.Padding(1, 7), style.Radius(6))
			})
			sub := pk.Description
			if sub == "" {
				sub = fmt.Sprintf("%d skills · %d hooks · %d MCP", pk.Skills, pk.Hooks, len(pk.MCPServers))
			}
			// TODO(mygo 1.0): .TextColor(p.OnSurfaceVariant) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(sub).Style(style.FontSize(12), style.TextColor(p.OnSurfaceVariant), style.SingleLine(true), style.Ellipsis("…"))
		})
		en := pk.Enabled
		// TODO(mygo 1.0): ui.Switch takes a signal in 1.0, not a pointer: keep en in a *ui.Signal and pass it
		// TODO(mygo 1.0): ui.Switch takes a label in 1.0, as Checkbox does: ui.Switch(on, "Label")
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		a.switchFor(en, pk.Name, func(v bool) { a.do(a.C.TogglePlugin(pk.Name, v)) })
		a.iconButton("plug-del:"+pk.Name, "trash", locales.Remove()).OnClick(func() {
			defer a.touch()
			a.do(a.C.RemovePlugin(pk.Name))
		})
	})
}
