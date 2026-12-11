# Where the app differs from the design

Design: `design/redesign-apple.html`. Found by running `scripts/demo.sh` (2026-12-11).
Only the new-session screen has been compared so far; the other screens still need a pass.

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
