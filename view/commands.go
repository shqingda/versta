package view

import (
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/shqingda/versta/locales"
	"github.com/shqingda/versta/proto"
)

type label func(locales.Messages) string

func (l label) text() string { return l(locales.In(i18n.Locale())) }
func (l label) matches(q, aliases string) bool {
	for _, v := range []string{aliases, l(locales.In("zh-Hans")), l(locales.In("en"))} {
		if strings.Contains(strings.ToLower(v), q) {
			return true
		}
	}
	return false
}

// rank is how well the label, in either language, answers q.
func (l label) rank(q, aliases string) int {
	return rankNames(q, []string{l(locales.In("zh-Hans")), l(locales.In("en"))}, aliases)
}

func idle(s *Store) bool { return hasSession(s) && !s.c.Busy }
func canCommit(s *Store) bool {
	return idle(s) && len(s.c.Workspace.SelectedPaths()) > 0 && !s.c.Workspace.Committing
}

func (s *Store) nextWaiting() string {
	for _, x := range s.c.Sessions {
		if x.ID != s.currentID() && s.mark(x) == "wait" {
			return x.ID
		}
	}
	return ""
}

// UI requests only open or focus controls. The regular handlers still
// perform the action, including confirmations for destructive operations.
func (s *Store) requestControl(id string) {
	s.control = id
	s.controlRev++
}

func (v *Versta) ControlShown(rev int) error {
	return v.s.act(func() ([]proto.Command, error) {
		if rev == v.s.controlRev {
			v.s.control = ""
		}
		return nil, nil
	})
}

func (s *Store) executeCommand(id string) ([]proto.Command, error) {
	c := s.c
	switch id {
	case "stop":
		return c.Cancel()
	case "compact":
		return c.Compact()
	case "pin", "unpin":
		on := id == "pin"
		return c.Flag(proto.SessionFlag{SessionID: s.currentID(), Pinned: &on})
	case "archive", "unarchive":
		on := id == "archive"
		return s.archive(s.currentID(), on)
	case "unread":
		mark := "unread"
		return c.Flag(proto.SessionFlag{SessionID: s.currentID(), Mark: &mark})
	case "next":
		s.page = PageSession
		return c.Open(s.nextWaiting())
	case "effort", "findfile":
		s.pal = palette{open: true, list: id}
		return nil, nil
	case "plan", "goal", "build":
		agent := ""
		if id == "plan" {
			agent = proto.AgentPlan
		} else if id == "goal" {
			agent = proto.AgentGoal
		}
		return c.Update(proto.SessionUpdate{Agent: &agent})
	case "changes", "files", "browser":
		s.page = PageSession
		return s.showTab(id)
	case "commit", "pr":
		s.page = PageSession
		s.insp.tab = TabChanges
		s.requestControl(id)
		return s.showInspector(true, ScopeUncommitted)
	case "push":
		return c.Push()
	case "rename", "delete", "btw":
		s.page = PageSession
		s.requestControl(id)
		return nil, nil
	case "automations", "schedule":
		s.page = PageAutomations
		if id == "schedule" {
			s.requestControl(id)
		}
		return c.ReadAutomations()
	case "light", "dark", "auto":
		if id == "auto" {
			id = ""
		}
		return s.updateSettings(SettingsPatch{Theme: &id})
	case "lang-auto", "zh-Hans", "en":
		lang := id
		if lang == "lang-auto" {
			lang = ""
		}
		return s.updateSettings(SettingsPatch{Language: &lang})
	case "maximize-inspector":
		if !s.insp.open {
			s.insp.open = true
		}
		s.insp.maximized = !s.insp.maximized
		return nil, nil
	case "new-terminal":
		s.page = PageSession
		s.insp.open, s.insp.tab = true, TabTerminal
		_ = s.terminalAction("new", "")
		return nil, nil
	case "usage":
		return s.readQuota(true), nil
	case "toggle-daemon":
		if s.c.Settings == nil {
			return nil, errNoRequest
		}
		on := !s.c.Settings.BackgroundDaemon
		return s.updateSettings(SettingsPatch{BackgroundDaemon: &on})
	case "detail-compact", "detail-standard", "detail-detailed":
		d := strings.TrimPrefix(id, "detail-")
		if d == "standard" {
			d = ""
		}
		return s.updateSettings(SettingsPatch{Detail: &d})
	case "toggle-sleep":
		if s.c.Settings == nil {
			return nil, errNoRequest
		}
		on := !s.c.Settings.PreventSleep
		return s.updateSettings(SettingsPatch{PreventSleep: &on})
	case "toggle-notify":
		if s.c.Settings == nil {
			return nil, errNoRequest
		}
		next := "background"
		if s.c.Settings.NotifyWhen != "never" {
			next = "never"
		}
		return s.updateSettings(SettingsPatch{NotifyWhen: &next})
	}
	return nil, errNoRequest
}

type updateChecker interface{ CheckForUpdates() }

func extraCommands() []paletteCommand {
	var cmds []paletteCommand
	add := func(id, icon, aliases string, name label, when func(*Store) bool) {
		cmds = append(cmds, paletteCommand{id: id, icon: icon, name: name, aliases: aliases, when: when, run: func(s *Store) ([]proto.Command, error) { return s.executeCommand(id) }})
	}
	history := func(s *Store) bool { return hasSession(s) && len(s.c.Entries) > 0 }
	add("stop", "stop", "cancel interrupt 终止 取消", locales.Messages.Stop, func(s *Store) bool { return hasSession(s) && s.c.Busy })
	add("rename", "edit", "改名 title", locales.Messages.Rename, history)
	add("pin", "pin", "固定", locales.Messages.Pin, func(s *Store) bool { return history(s) && !s.c.Current.Pinned })
	add("unpin", "pin", "取消固定", locales.Messages.Unpin, func(s *Store) bool { return history(s) && s.c.Current.Pinned })
	add("archive", "archive", "archive 收起", locales.Messages.Archive, func(s *Store) bool { return history(s) && !s.c.Current.Archived })
	add("unarchive", "archive", "restore 恢复", locales.Messages.Unarchive, func(s *Store) bool { return history(s) && s.c.Current.Archived })
	add("delete", "trash", "remove 移除", locales.Messages.DeleteSession, func(s *Store) bool { return idle(s) && history(s) })
	add("unread", "message", "未读", locales.Messages.MarkUnread, history)
	add("backup", "archive", "backup 导出 json", locales.Messages.BackupSession, idle)
	add("restore", "folder", "restore 导入 json", locales.Messages.RestoreSession, hasSession)
	add("export", "copy", "导出 export markdown", locales.Messages.CopyMarkdown, history)
	add("compact", "sparkles", "压缩上下文 summarize", locales.Messages.CompactNow, func(s *Store) bool { return idle(s) && withEntries(proto.CanCompact)(s) })
	add("btw", "message", "btw 旁问", locales.Messages.SideAsk, func(s *Store) bool { return hasSession(s) && s.c.Can(proto.CanSideAsk) && len(s.c.Approvals) == 0 })
	add("next", "next", "waiting 等待", locales.Messages.NextWaiting, func(s *Store) bool { return s.nextWaiting() != "" })
	add("effort", "cpu", "reasoning 推理强度", locales.Messages.SwitchEffort, hasSession)
	add("plan", "panel", "plan 计划", locales.Messages.PlanMode, func(s *Store) bool { return hasSession(s) && idle(s) && s.c.Current.Agent != proto.AgentPlan })
	add("goal", "sparkles", "goal 目标 持续", func(m locales.Messages) string {
		if m.Language() == "Language" {
			return "Goal Mode"
		}
		return "Goal 模式"
	}, func(s *Store) bool { return hasSession(s) && idle(s) && s.c.Current.Agent != proto.AgentGoal })
	add("build", "panel", "build plan goal 计划 目标", locales.Messages.PlanModeOff, func(s *Store) bool {
		return idle(s) && (s.c.Current.Agent == proto.AgentPlan || s.c.Current.Agent == proto.AgentGoal)
	})
	add("commit", "fork", "git commit 提交改动", locales.Messages.Commit, canCommit)
	add("pr", "fork", "pull request 创建 PR", locales.Messages.CreatePR, canCommit)
	add("push", "fork", "git push 推送", locales.Messages.Push, func(s *Store) bool { return idle(s) && s.c.Workspace.Ahead > 0 && !s.c.Workspace.Pushing })
	add("changes", "panel", "diff review 审查", locales.Messages.ShowChanges, hasSession)
	add("files", "file", "tree 文件树", locales.Messages.TabFiles, hasSession)
	add("browser", "panel", "web 网页", locales.Messages.TabBrowser, hasSession)
	add("maximize-inspector", "panel", "maximize restore zoom panel 放大 缩小 最大化 还原 面板", locales.Messages.MaximizePane, hasSession)
	add("new-terminal", "terminal", "terminal shell tab 新建终端", locales.Messages.NewTerminal, hasSession)
	add("usage", "sparkles", "usage quota 额度 用量", locales.Messages.UsageQuota, nil)
	add("findfile", "file", "find file 搜文件", locales.Messages.SearchFileName, hasSession)
	add("editor", "edit", "vscode code 编辑器", locales.Messages.OpenInEditor, func(s *Store) bool { _, ok := preferredEditor(); return hasSession(s) && ok })
	add("automations", "clock", "schedule 定时", locales.Messages.Automations, nil)
	add("schedule", "clock", "schedule 定时", locales.Messages.NewAutomation, nil)
	add("updates", "next", "update 升级", locales.Messages.CheckForUpdates, func(s *Store) bool { _, ok := s.host.(updateChecker); return ok })
	for _, pane := range []struct {
		id, aliases string
		name        label
	}{
		{"accounts", "", locales.Messages.AccountsAndModels},
		{"engines", "codex claude grok pi opencode 引擎 底座", locales.Messages.EngineSettings},
		{"general", "", locales.Messages.General},
		{"look", "theme appearance 外观 主题", locales.Messages.Appearance},
		{"terminal", "shell 终端", locales.Messages.Terminal},
		{"keys", "shortcuts 快捷键", locales.Messages.ShortcutsPane},
		{"perms", "permissions 权限", locales.Messages.PermissionsPane},
		{"browser", "web 浏览器", locales.Messages.SettingsBrowser},
		{"ext", "skills mcp lsp memory 扩展 技能 记忆", locales.Messages.Extensions},
	} {
		add("settings/"+pane.id, "settings", "settings 设置 "+pane.id+" "+pane.aliases, func(m locales.Messages) string { return m.Labeled(m.Settings(), pane.name(m)) }, nil)
	}
	for _, th := range []struct {
		id, aliases string
		name        label
	}{
		{"auto", "system auto 跟随系统 自动", locales.Messages.ThemeAuto},
		{"light", "light 浅色 亮色", locales.Messages.ThemeLight},
		{"dark", "dark 深色 暗色", locales.Messages.ThemeDark},
	} {
		add(th.id, "settings", "theme appearance 主题 外观 "+th.aliases, func(m locales.Messages) string { return m.ThemeTo(th.name(m)) }, func(s *Store) bool { return s.c.Settings != nil })
	}
	for _, lang := range []struct {
		id, aliases string
		name        label
	}{
		{"lang-auto", "system auto 跟随系统 自动", locales.Messages.ThemeAuto},
		{"en", "en english 英文 英语", func(locales.Messages) string { return "English" }},
		{"zh-Hans", "zh chinese 中文 简体中文", func(locales.Messages) string { return "简体中文" }},
	} {
		add(lang.id, "settings", "language 语言 "+lang.aliases, func(m locales.Messages) string { return m.Labeled(m.Language(), lang.name(m)) }, func(s *Store) bool { return s.c.Settings != nil })
	}
	for _, d := range []struct{ id, aliases, zh, en string }{
		{"detail-compact", "compact 简洁", "简洁", "Compact"},
		{"detail-standard", "standard default 标准 默认", "标准", "Standard"},
		{"detail-detailed", "detailed verbose 详细", "详细", "Detailed"},
	} {
		add(d.id, "settings", "detail 详略 显示 "+d.aliases, func(m locales.Messages) string {
			if m.Language() == "Language" {
				return "Detail Level: " + d.en
			}
			return "显示详略：" + d.zh
		}, func(s *Store) bool { return s.c.Settings != nil })
	}
	add("toggle-sleep", "settings", "sleep prevent awake 防休眠 保持唤醒", func(m locales.Messages) string {
		if m.Language() == "Language" {
			return "Toggle Prevent Sleep"
		}
		return "切换运行时防休眠"
	}, func(s *Store) bool { return s.c.Settings != nil })
	add("toggle-notify", "settings", "notify notification 通知 提醒", func(m locales.Messages) string {
		if m.Language() == "Language" {
			return "Toggle Background Notifications"
		}
		return "切换后台通知"
	}, func(s *Store) bool { return s.c.Settings != nil })
	add("toggle-daemon", "settings", "daemon background 后台 常驻", func(m locales.Messages) string {
		if m.Language() == "Language" {
			return "Toggle Keep Running After Quitting"
		}
		return "切换退出后继续运行"
	}, func(s *Store) bool { return s.c.Settings != nil })
	return cmds
}
