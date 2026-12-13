# 场景验收

用临时项目、模拟服务和隔离数据。每次只验证本次改动涉及的场景，提交前按[交接文档第 5 节](handoff.md#5-检查)跑一遍完整检查。界面改动用无头浏览器查看浅色和深色。真实窗口由用户运行 demo 验收，不使用真实账号。

| 阶段 | 操作与预期 | 记录 |
|---|---|---|
| P0 | 排三条，重启后删除一条、发送一条，剩下一条保持暂停 | TestQueueAfterRestart 模拟内核通过，未测真实进程强杀 |
| P0 | 重启后草稿保留图片名称与内容，发送后清除 | TestDraftImageAfterRestart 模拟模型，普通文件仍是路径引用 |
| P0 | 两个会话写同一目录，后者显示等待原因。备份恢复到新会话，原数据不变 | TestQueueAcrossSessions 和 TestRestoreSessionBackup 离线通过，未测原生文件对话框 |
| P1 | 模拟 Codex 审批、重启后更换默认值、原线程续聊、停止、停用。通用 ACP v2 连续两轮 | TestExternalSession、TestExternalACP 离线通过。未用真实账号、真实 Codex 或第三方 ACP 服务验收 |
| P2 | 审阅计划、批准后暂停、继续、文件审批、核对工具记录、人工验收 | TestPlanReviewAndResume 离线通过。Ogma 拒绝旧版计划 ID 的用例通过。未在真实项目中验收测试失败和未运行的展示 |
| P3 | 两个独立工作树改同一行，合并冲突后取消，两边内容仍在。终端重开不重放命令 | TestWorktreeSessions 用模拟模型验证两棵工作树并行。TestReviewConflict 在临时 Git 仓库验证中止、选版本和清理。TestTerminalTabs 用隔离的 sh 验证恢复目录且命令只执行一次。已看浅深色无头截图，未测真实 WebView 或进程强杀 |
| P4 | 保留用户暂存，选择部分改动提交，检查 PR 与测试结果对应同一提交 | TestPartialText、TestCommitSelection 通过。TestPushCreatePRAndChecks 用临时远端和模拟 gh，核对测试读取提交版本、旧提交被拒、PR 状态回读。浅深色无头截图已看，未建真实 PR |
| P5 | 隔离安装升级，键盘可完成主流程，记录长会话切换与搜索耗时 | 部分通过，明细见下。Bun 漏读请求的修复只过了常规测试，正式签名私钥缺失 |

## P5 明细 · 2026-12-13

环境：Apple 芯片 Mac，macOS 27.2，Versta 0.1.0，Ogma 0.4.0（`bc26e9e`），MyGo v1.0.0-beta.10，Bun 1.4.5。

- **键盘**：无头 Chrome 走查 14 个界面，每个停靠点可到达且有名称，菜单可用键盘打开、选择、关闭并还回焦点。选项组只占一个 Tab 停靠点，用方向键选择。真实 WebKit 未测，那里要在系统设置开启「键盘导航」，Tab 才会停在按钮上。
- **长会话**：打开 2,500 轮会话 3–5 ms，跳到首条消息 82–86 ms。8 万条消息全库搜索 2–166 ms，会话内搜索 68–126 ms。页面切换到已载入 5,000 项的会话 26–34 ms，滚动每帧中位 16.7 ms、最长 23 ms。用 `BenchmarkLongHistory` 和 `TestLongSession` 复测 Go 部分，页面数字来自无头 Chrome。
- **安装与升级**：在独立克隆里用临时密钥、另一个应用标识、独立 HOME 和隐藏窗口打包。从磁盘映像装 0.1.0，经本机更新源升到 0.1.1 并自动重启，会话标题和草稿保留，签名校验通过。更新包改动一个字节即被拒绝，仍留在 0.1.0。应用 124 MB，磁盘映像 38 MB，更新包 53 MB。
- **打包的 Ogma**：除 TestPlanReviewAndResume 偶发超时外，`./ogma` 端到端测试用打包后的程序通过。
- **偶发卡死**：请求已写入 Ogma 的标准输入，Bun 没有读出，界面一直等待。加负载时 Bun 约 1% 的测试出现（240 次中 3 次），Node 320 次未出现。Ogma 已改为不暂停输入（`acp-serve.ts` 的 `flowingInput`），新增 4 项单元测试，ACP 测试 65 项、`./ogma` 端到端测试在默认运行时和 Bun 下各跑一遍通过。**没有在高负载下复测，不能说已消除**。

未验证：正式密钥签名的更新、Apple 公证、差分更新、从 GitHub 下载更新、别的 Mac、真实窗口。打包的 Ogma 不含 `node-pty` 和 `playwright`：终端用 Bun 自带的实现，不受影响。浏览器工具默认关闭，在 Ogma 配置里打开 `browser.enabled` 后会因缺 `playwright` 报错。

- **文件页**：只读和文件内查找。TestFindLines 验证匹配位置，无头 Chrome 验证 ⌃F、⌘F、⌘G、上下跳转、Esc，以及全选文字与原文一致。最大化时会话标题和侧栏按钮保留。真实窗口未测。

验收记录写明已验证范围。无头截图不能替代真实 WebView，模拟响应不能代表服务商实测。
