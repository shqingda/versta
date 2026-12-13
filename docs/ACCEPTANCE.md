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
| P4 | 保留用户暂存，选择部分改动提交，检查 PR 与测试结果对应同一提交 | TestEditorKeepsConflict、TestPartialText、TestCommitSelection 通过。TestPushCreatePRAndChecks 用临时远端和模拟 gh，核对测试读取提交版本、旧提交被拒、PR 状态回读。浅深色无头截图已看，未建真实 PR |
| P5 | 隔离安装升级，键盘可完成主流程，记录长会话切换与搜索耗时 | 待验 |

验收记录写明已验证范围。无头截图不能替代真实 WebView，模拟响应不能代表服务商实测。
