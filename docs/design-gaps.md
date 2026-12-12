# Where the app differs from the design

Design: `design/redesign-apple.html`. The new-session screen was found by
running `scripts/demo.sh` (2026-12-11); every other screen by screenshots in a
headless browser (2026-12-12): the design with `?only=<id>`, the app with the
dev server and `?preview=N`, `?view=<name>` (views `go test ./view -record`
writes) or `?window=settings`. Differences that come only from the demo's
data (titles, "script" as the model, no account) are left out.

## New session (design screen `#new`)

- [x] The + button sat in the middle of the composer. It used the send button's
      class, so `.composer.tall .send { margin-left: auto }` pushed it right too.
      It now has its own `.plus` class.
- [x] The "从这里开始" list is missing (fix the failing test, review the
      uncommitted changes, write AGENTS.md), and so is the line under the
      heading ("main 分支 · 2 个未提交改动"); the app shows "calc · main".
- [x] Composer footer. Design: project (folder icon, ⌃), branch (branch icon, ⌃),
      an "独立工作树" checkbox, then on the right the model ("Opus 5.5 高") and
      permissions ("自动"). App: "calc  demo  手动 ⌃", all on the left, no icons,
      no branch, no worktree checkbox, and the model shows the account name.
- [x] Placeholder. Design: "描述任务，@ 引用文件，/ 运行命令". App: "描述任务，用 @
      引用文件，/ 调用操作".
- [x] Toolbar. Design: only the title "新会话". App: also "calc · main", the
      inspector button and ⋯, which do nothing before the first message.
- [x] Sidebar. The design does select a "新会话" row under the project (the
      top 新会话 item is not selected), but that row shows no time; the app's
      said "刚刚". A session with nothing in it now has no time.

Fixed in Go, apart from layout: the starts come from the folder (a test
command it has, uncommitted files, no AGENTS.md), the line from its branch
and uncommitted files, the footer from the workspace (branch, branches, a
worktree when it is a git repo) and the account's models. Picking another
project moves the empty session there. Checked against `?only=new` with the
dev server's `?view=new` (recorded by `TestFreshSession -record`).

## Session (`#session`, `#collapsed`, `#approve`, `#question`)

- [x] The change line at the end of a turn. Design: "2 个文件有改动
      calc.go, calc_test.go +12 −3 … 审查改动 ›". App: "改了 2 个文件 +12 −3 …
      18 秒". It now names the files (the first three) and links to the
      inspector; the time and cost are gone from it, as in the design.
- [x] The row under the last reply (copy, retry, the time it ended) was
      missing. Copy copies the reply; retry takes the turn back (its files too
      when they changed) and sends its prompt again. The design's 👍 has
      nothing behind it and is left out.
- [x] Toolbar while running. Design: "正在运行 · 0:42". App: "正在运行". Go
      sends when the turn started; the page counts.
- [x] Placeholders. Running: "排队一条消息，⌘↩ 立即插入" (was "运行中：↩ 排队，
      ⌘↩ 插话"). Approval: "或者直接告诉它别的做法…". Question: "或者用自己的话
      回答…".
- [x] Waiting on an approval or a question the composer showed stop; the
      design shows send. Stop shows only while the turn runs.
- [x] The running row counts the step's seconds ("· 12 秒"), from the
      time the kernel's tool event carries.

## Menus (`#filter`, `#slash`, `#more`, `#palette`)

- [x] Project filter: matches.
- [x] `/` menu. Design: review, init, compact, fork, side, rewind. App: new,
      init, review, changes, find, … with the agent's commands far down. The
      agent's now come first in the design's order, then what opens part of
      the app. The design's `/side` is the app's `/btw`; `/rewind` has no
      command yet.
- [x] ⋯ menu lacked "复制会话为 Markdown", "用 VS Code 打开" (the first editor
      installed: VS Code, Cursor, Zed, …) and "迁移到 Worktree" (or back, when
      the session is in one; only when idle in a git repo).
- [x] ⌘K. Placeholder "搜索会话，或输入命令" (was "搜索会话、操作和消息"); each
      command has its own icon (all had a terminal); the scrim is a third as
      dark, as the design's `.06`.
- [x] ⌘K has "切换模型…" (the palette then lists the session's models) and
      "打开终端面板" (the inspector's 终端 tab).
- [x] ⌘K has one "切换权限模式…", which lists the three modes with their
      notes, the session's checked.

## Empty (`#empty`)

- [x] The drop zone ("或者把文件夹拖到这里": the window's OnFileDrop hands Go
      the folder), the footer's "选择项目" and the placeholder "选好项目后，
      在这里描述任务" with sending off. The app opened from Finder (in /)
      starts with no project, and the client no longer tries to start a
      session with no folder, which failed the connection. The drop itself
      is not tried in a real window.
- [x] The sidebar says "还没有会话" under 最近 when there are none.

## Scheduled tasks (`#auto`, `#auto-new`)

- [x] The list matches. The sheet was compared in code (it needs Go to open):
      name, prompt with the model, trigger, project, permissions, advanced,
      next run, cancel and create are all there.

## Settings (`#set-*`)

- [x] General: labels now read as the design's ("排队", "输入建议", "何时通知"
      / "只在 Versta 在后台时", "等你允许或回答时", "做完时", "出错时", "Dock 图标显
      示待处理数", "运行中阻止电脑睡眠").
- [x] General: "回车键" (发送, or 换行 with ⌘↩ sending), kept in the settings.
- [ ] General: the design's "语言" row is missing: it needs MyGo to switch
      locales while running.
- [x] Appearance: glass "通透 / 着色", the accent color (six, from tokens
      `accent-*`), "降低透明度" (also on with the system's
      prefers-reduced-transparency), thumbnails drawn as the design's little
      windows, and "减少动态效果" (was "减弱"). All windows follow them.
- [ ] Appearance: "代码主题" is missing; diffs have no syntax colors yet.
- [x] Permissions: the empty list said its note twice; it now says "还没有。"
      and the note stays under it.
- [x] Accounts: "添加账号…" opens a sheet: providers (sign-ins first, then
      API keys), a provider's sign-ins or key field, then what to do in the
      browser (or the device code) until the account arrives; closing the
      sheet gives the sign-in up. Checked with a fake sign-in only, never a
      real account.
- [x] Accounts: effort is a 低/中/高 segmented control; the composer's
      menu keeps every level.
- [x] Extensions: Agents (read-only), Hooks (add, edit, remove the ones the
      user wrote) and 插件 (install from a folder or git, turn off, remove)
      tabs; the + button adds an MCP server, a hook or a plugin. MCP rows
      show a status dot.
- [x] MCP 重试 and 登录. A server that failed shows 重试 (the kernel's
      mcp.retry dials it again). A remote server that answers 401 shows
      "需要登录" and 登录: mcp.login runs the OAuth sign-in (discovery, dynamic
      client registration, PKCE) in the default browser, with a callback on
      127.0.0.1, and keeps the token in the keychain under "versta-mcp",
      refreshing it as it goes. Not tried against a real provider.
- [x] 快捷键: the keys the app answers, by part (App, composer, approvals),
      read-only for now.
- [x] 浏览器: where downloads go (the main window's downloads follow it),
      and clearing the browser's history and cookies (MyGo's
      `Session.ClearData`). Asking where to save each download is left out:
      it needs a modal dialog inside the download listener, not checked yet.
- [ ] The design's window has back/forward arrows by the title and "Versta
      0.9.2 · 已是最新" at the bottom of the sidebar; the app shows the
      version only, and no arrows.

## Inspector (`#session` with the panel)

- [x] 文件: the session's folder as a tree (folders open in place; .git
      and node_modules left out), the picked file with line numbers, and
      打开 in the editor. Not highlighted yet (see 代码主题).
- [x] 终端: the commands the session ran, the user's and the agent's, with
      what they printed, and a line that runs one as `!command` does. Not a
      live terminal: there is no PTY behind it.
- [x] 浏览器: tabs and an address bar that Go keeps (in the settings'
      browser tabs, which 清除 in the Browser pane forgets), the page in an
      iframe. The agent's browser tool still has no driver, and sites that
      forbid framing show nothing.
- [x] In a git folder the inspector opens on "未提交的改动" (the turn's
      "审查改动 ›" still opens the session's). The commit box comes first,
      filled with a message the light model (or the session's) drafts from
      the diff ("提交说明已根据改动生成，可以直接改"); 全部撤销 and each
      file's 撤销 take files back to HEAD after a confirm sheet (the kernel's
      new workspace.discard; new files are deleted); 提交 ▾ adds 创建 PR.

## Where this stands (2026-12-12)

Compared: every design screen (session, collapsed, approve, question,
filter, slash, more, palette, new, empty, auto, auto-new, all settings
panes). Fixed: everything marked [x] above, each checked by a Go test and
a headless screenshot of its recorded view; nothing was tried in a real
window. Still open, with what each needs:

- 语言: MyGo switching locales while the app runs;
- 代码主题 for the terminal tab: the code colors cover diffs and files
  (Go tokenizes with chroma; 跟随外观 / GitHub / 不着色), not terminal output;
- the window's back/forward arrows and "已是最新": a history of pages and
  the updater's state in the view;
