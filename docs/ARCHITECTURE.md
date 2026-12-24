# Versta 中文导读

Versta 是桌面端。React 只负责显示，状态和判断都在 Go，模型调用和工具执行交给智能体。

```text
web/        React：渲染视图，把操作发给 Go
  │  MyGo 绑定（调用）          ↑ view 事件（差异 Patch）
view/       把状态投影成界面要显示的内容，所有改动都在一个循环里执行
client/     协议状态机，不做 IO：发命令、收事件、断线后查回执
  │  proto 命令和事件，进程内 io.Pipe 上的 JSONL
ogma/       调度会话：开始、排队、审批、取消，连接三种智能体
  ├─ host/  本地能力：SQLite 记录、Git、工作树、终端、设置
  └─ acp-go → Ogma 子进程，或 Codex、外部 ACP 智能体
```

依赖只朝下，由各包的 `arch_test.go` 检查。只有 `ogma/` 直接使用 acp-go。

| 仓库 | 拥有的状态和规则 | 中文导读 |
|---|---|---|
| Versta | 项目、会话入口、桌面任务、待发送内容、审查与显示 | 本文 |
| ../ogma | 模型调用、账号凭据、工具执行、内核会话 | `docs/guide.zh-CN.md` |
| ../acp-go | ACP v2 消息、连接、能力协商 | `ARCHITECTURE.zh-CN.md` |

## 从哪里读

1. [一条消息的往返和一次失败恢复](r0/README.md)，先有全局印象。
2. [main.go](../cmd/versta/main.go) 的 `main` 和 `startOgma`：各部分怎样接起来。
3. [turn.go](../ogma/turn.go)：一轮对话怎样开始和取消。[updates.go](../ogma/updates.go) 的 `endTurnLocked`：怎样结束。
4. [connection.go](../client/connection.go)：断线和回执。[sync.go](../client/sync.go)：怎样补齐缺的事件。
5. [store.go](../view/store.go) 的 `loop` 和 `flush`，再到 [store.ts](../web/src/store.ts) 的 `applyPatch`。

想练习讲解，看[面试手册](interview.md)。

## 关键取舍

| 决定 | 得到什么 | 代价 |
|---|---|---|
| 界面的判断都放在 Go | 不开窗口就能测试大部分行为 | 每次刷新都要投影并比较视图 |
| 同一进程内也走 JSONL 协议 | 断线、重连和回执只有一条路径，界面不依赖具体内核 | 多一次编码和解码 |
| 桌面和内核各有一层队列 | 同一目录一次只跑一轮，未送出的提问退出后还在 | 要分清消息现在归哪一层 |
| 结果未知时不重发 | 不会重复执行写操作 | 需要用户自己判断是否再发一次 |

## 恢复与接入

- 分清本地待发、已交给内核和结果未知。待发项按会话保存，恢复后由用户决定发送或删除。已交给内核的操作用回执核对，未知时禁止自动重试写入。
- Versta 按会话保存接入方式和远端会话标识。ogma/external.go 复用本地会话队列和审批，codex.go 对接 app-server，pi.go 和 claude.go 对接各自的协议，acp_client.go 连接 ACP v1 和 v2。外部 CLI 使用自己的认证，不共享 Ogma 凭据。
- 每个外部会话有一个常驻进程（ogma/links.go），多轮共用，它启动的后台命令、MCP 服务器和内存状态因此留得住。空闲 30 分钟，或空闲的超过 4 个时，关掉输入让它自己退出，3 秒后才强制结束。程序、参数、环境变量、登录或配置文件变了，下一轮用原标识在新进程里恢复。停止时先按协议请求中断，没有回应才结束进程。
- 常驻期间 Codex 会占住这个线程，Codex Desktop 或 CLI 要等进程退出后才能打开同一个线程。
- 新开 Codex 进程后先等它加载完插件（plugin/installed，最多 3 秒）再开始第一轮，否则这一轮看不到从账号同步的插件技能。
- 模型和强度以用户在 Versta 里选的为先，其次是 Agent 自己的配置，再次是目录里的默认。模型不支持的强度不发送。Agent 实际采用的值写回会话，所以显示和发送一致。目录里没有强度的 Agent（OpenCode、自选 ACP）按模型单独询问，用一个临时会话，问完删除（ogma/acp_models.go）。
- 切换 Agent 的菜单、命令面板、设置和定时任务共用 [agent_options.go](../view/agent_options.go) 的列表和 [AgentMenu](../web/src/components/AgentMenu.tsx)。供应商取自模型 ID 里 `/` 前的部分，全部模型都带且不止一家时才多一层。没登录的 Agent 由 external_models.go 判断，登录文件一变就重查。登录命令只填进终端，由用户按回车。
- 没有手动设置过的内置 Agent，装了就是打开，没装就是关闭且不能打开；手动关闭的保持关闭。Claude Code 和 Antigravity 使用订阅登录，第一次仍由用户确认后打开（proto.NewAgent）。
- 只显示当前连接支持的操作。找不到原 CLI 时保留历史并提示重新连接。普通终端进程不算会话接入。
- React 只保留焦点、滚动和临时展开等显示状态。业务判断、持久化与恢复留在 Go。

## 从切换工作树读懂 Host

先看[一条消息的往返路径](r0/README.md)，再看一次目录切换。前者能看出谁在执行回合，后者能看出谁负责保存工作。

1. [会话调度](../ogma/sessions.go)用 `holdMove` 协调目录切换。Versta 的 `ogma` 包知道会话是否在运行，也负责切换后恢复内核对话。
2. [Host](../host/worktree.go)执行本地 Git 操作。`EnableWorktree` 从 HEAD 创建工作树，新会话可用 `StartWorktreeFrom` 换成别的分支。`host/deps.go` 随后在后台装依赖，第一轮由 `awaitInstall` 等它结束。若会话已有回合，复制未提交的改动。复制或保存元数据失败时，尝试撤销这次创建，返回原始错误。
3. Host 保存原仓库、工作树路径和分支，更新传入的 `x.Cwd`。调用方再写会话表，最后切换内核对话。三步分别执行，排查失败时按这个顺序检查实际目录、会话记录和内核会话 ID。
4. 主动切回本地时，`handoffWorktreeToLocal` 检查冲突，只允许快进合并。删除会话时则走 `onlyInWorktree`。未提交的内容可能只在目录里，独有的提交可能只在分支上，因此两者要分别判断。例子见 [TestDeletedWorktreeKeepsWork](../host/worktree_test.go)。

[Git 命令](../host/git.go)按输出格式选择入口。读分支名或返回错误用 `gitExec`。解析状态行用 `gitOut`，例如 ` M file` 的首个空格表示索引未改动。传递二进制补丁时直接用 `gitCommand` 接管输入输出和错误处理。

## MCP 和技能

设置、信任和登录归 `host/`，连接服务器和读取技能归 Ogma。[syncResources](../ogma/resources.go) 在每轮开始前比较一次，有变化才把启用的内容交过去。所以改设置、刷新令牌和 Ogma 重启走的是同一条路，回合进行中的改动从下一轮开始生效。

设置页显示的状态来自 Versta 自己的连接，模型调用工具走 Ogma 的连接，同一个服务器会启动两份。外部智能体使用它们自己的配置，不受这里影响。

## Hooks

工具由 Ogma 执行，hooks 的命令由 Versta 执行。Ogma 在每次工具执行前后发 `_ogma/hooks/run` 来问，[runToolHooks](../ogma/hooks.go) 把工具名换成 Versta 的，再交给 [PreToolHooks](../host/hooks_run.go) 等运行命令。这样脚本收到的内容和规则里的工具名都不依赖 Ogma 内部的叫法，设置改完马上生效。

- `PreToolUse` 在审批之后运行，退出码 2 阻止工具。其他失败放行；Ogma 问不到 Versta 时不放行。
- `PostToolUse` 只在工具成功后运行，输出附在结果后面给模型看。
- `Stop` 在一轮正常结束后于后台运行，不挡下一条消息。
- 子智能体的调用同样受约束。外部智能体不经过这里。

hooks 不在沙箱里运行，所以项目自带的（`.versta/hooks.json`、`.claude/settings.json` 和项目插件）要用户在设置里逐条启用，没启用的不执行。[ListHooks](../host/hooks.go) 标出哪些还在等，同意的内容按项目文件夹、事件、匹配规则和命令全文记录，改了任何一项都要重新启用。命令引用的脚本文件变了不会重新询问，这一点和 MCP 相同。用户自己在设置里写的直接可用。

## 清理复核

R6 删掉了确实没人用的部分：五个前端转导出文件，`Client` 的 `FindFiles`、`SaveSkill`、`RemoveSkill`、`OpenPreview`、`ReadPreview`，以及旧内核留下的几个辅助函数。对应的协议方法仍由 Host 处理。下面这些继续保留。

| 入口 | 为什么保留 |
|---|---|
| `host/preview` | [Host.Handle](../host/commands.go) 仍处理 `preview.open` 和 `preview.state`。要退役得先改协议。 |
| 两套文件搜索 | 桌面搜索走 [searchProjectFiles](../view/panes.go)，文件名优先且限制扫描量。协议 `files.find` 走 [Match](../host/workspace/find.go)，按字符顺序打分。合并会改变候选顺序。 |
| `Versta.ReloadFiles / RevertTurn` | [MyGo 绑定](../web/src/mygo.ts)仍导出两者。前者清空文件树缓存，后者和 `RevertFile` 都转交 `Client.Revert`。未发现对应的手写前端调用。 |

2026-12-22 又删掉一批从主程序走不到的代码：`host/preview` 的浏览器自动化、`workspace.Resolve`、`Store.RecordFileChange` 和它的两张表、Codex 与 Pi 的原生历史导入、`view` 的浏览历史。需要时从 `dc7ad83` 找回。剩下走不到的只有自迭代演练（`host/selfiter.go`）和后台测试用的入口。

数据库由 [Tidy](../host/store/tidy.go) 每天清理一次：30 天前的命令回执、旧版本留下的空表，以及升级前的旧备份。最近一份备份一直保留。

另外，`view.Versta.Prompt` 有离线端到端用例调用，`theme/` 是生成和一致性检查入口。两者都在使用。
