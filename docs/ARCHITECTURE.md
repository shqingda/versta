# 一次操作经过哪些地方

React 展示 Go 生成的视图，通过 MyGo 调用 view.Versta。view 把操作交给 client，client 生成 proto 命令。Versta 的 ogma/ 负责连接内核，host/ 负责本地文件、Git、终端和 SQLite。事件回到 client，view 再投影到界面。

| 仓库 | 拥有的状态和规则 | 修改示例 |
|---|---|---|
| Versta | 项目、会话入口、桌面任务、待发送内容、审查与显示 | 恢复队列、选择工作树 |
| ../ogma | 模型调用、账号凭据、工具执行、内核会话 | 查询服务商额度、计划执行 |
| ../acp-go | ACP v2 消息、连接、能力协商 | 协议字段与兼容性 |

## 恢复与接入

- 分清本地待发、已交给内核和结果未知。待发项按会话保存，恢复后由用户决定发送或删除。已交给内核的操作用回执核对，未知时禁止自动重试写入。
- Versta 按会话保存接入方式和远端会话标识。ogma/external.go 复用本地会话队列和审批，codex.go 对接 app-server，external_acp.go 连接 ACP v2。每轮按原标识恢复远端会话。外部 CLI 使用自己的认证，不共享 Ogma 凭据。
- 只显示当前连接支持的操作。找不到原 CLI 时保留历史并提示重新连接。普通终端进程不算会话接入。
- React 只保留焦点、滚动和临时展开等显示状态。业务判断、持久化与恢复留在 Go。

## 从切换工作树读懂 Host

先看[一条消息的往返路径](r0/README.md)，再看一次目录切换。前者能看出谁在执行回合，后者能看出谁负责保存工作。

1. [会话调度](../ogma/sessions.go)用 `holdMove` 协调目录切换。Versta 的 `ogma` 包知道会话是否在运行，也负责切换后恢复内核对话。
2. [Host](../host/worktree.go)执行本地 Git 操作。`EnableWorktree` 从 HEAD 创建工作树。若会话已有回合，复制未提交的改动。复制或保存元数据失败时，尝试撤销这次创建，返回原始错误。
3. Host 保存原仓库、工作树路径和分支，更新传入的 `x.Cwd`。调用方再写会话表，最后切换内核对话。三步分别执行，排查失败时按这个顺序检查实际目录、会话记录和内核会话 ID。
4. 主动切回本地时，`handoffWorktreeToLocal` 检查冲突，只允许快进合并。删除会话时则走 `onlyInWorktree`。未提交的内容可能只在目录里，独有的提交可能只在分支上，因此两者要分别判断。例子见 [TestDeletedWorktreeKeepsWork](../host/worktree_test.go)。

[Git 命令](../host/git.go)按输出格式选择入口。读分支名或返回错误用 `gitExec`。解析状态行用 `gitOut`，例如 ` M file` 的首个空格表示索引未改动。传递二进制补丁时直接用 `gitCommand` 接管输入输出和错误处理。

## R1 清理复核

下表记录仓内调用证据。未找到桌面调用的导出方法暂时保留，避免连带改变协议、绑定或数据格式。

| 入口 | 为什么保留 |
|---|---|
| `Client.OpenPreview / ReadPreview` | 未发现业务调用。[Host.Handle](../host/commands.go) 仍处理 `preview.open` 和 `preview.state`。R4 跳过预览内部整理。 |
| `Client.FindFiles` | 桌面搜索走 [searchProjectFiles](../view/panes.go)，文件名优先且限制扫描量。协议 `files.find` 走 [Match](../host/workspace/find.go)，按字符顺序模糊打分。合并会改变候选顺序。 |
| `Client.SaveSkill / RemoveSkill` | 没找到这两个封装的业务调用，Host 仍处理 `skill.save` 和 `skill.remove`。设置页启停技能走独立的 `ToggleSkill`。 |
| `Versta.ReloadFiles / RevertTurn` | [MyGo 绑定](../web/src/mygo.ts)仍导出两者。前者清空文件树缓存，后者和 `RevertFile` 都转交 `Client.Revert`。未发现对应的手写前端调用。 |
| `workspace.Resolve` | [测试](../host/workspace/workspace_test.go)覆盖符号链接和不存在的路径。单纯拼接路径无法判断解析后的目标是否在工作区内。 |
| `Store.RecordFileChange / FileChanges` | 找到[存储测试](../host/store/changes_test.go)，未找到生产调用。历史表仍区分文件不存在和内容为空，保留读写语义。 |

另外，`view.Versta.Prompt` 有离线端到端用例调用，`theme/` 是生成和一致性检查入口。两者都在使用。
