# 场景验收

## 成品化重构（2026-12-31 至 2027-01-01，本地开发版）

本轮使用 Apple M3 Pro、macOS 27.3.1 和 [Ogma f298c63](https://github.com/shqingda/ogma/commit/f298c63107ec0dac06bc21b224e9346bf1154de3)。常规自动验收由离线夹具响应，文件操作、命令、Git、应用窗口及内核进程在本机实际运行。真实模型的结果单列在下方。

| 场景 | 结果与边界 |
| --- | --- |
| 助手与会话 | 浅色和深色下核对内置助手、模型和会话去向。以模拟 CLI 验证 Codex、Grok Build、Claude Code、Pi、OpenCode 的会话边界。复核与交接只创建所选文字的草稿。复核在项目外打开，未强制只读。 |
| 计划与审查 | 五步中三步完成、一步受阻、一步跳过时显示 3/5。检查外部助手缺报、只报部分步骤及计划恢复。测试摘要关联会话、提交和命令，代码改变或无法核对时提示复测。文件和差异仍在右侧审阅栏。 |
| 报表升级 | `TestExportCompatibility` 执行 Node 兼容性检查。分开导出时两个接收方均通过。共用一份时停在确认范围，测试仍有失败。两条路径各需一次用户决策。 |
| 中断与权限 | `TestMarathon` 和打包后的 `TestA7PackagedRecovery` 验证异常退出与恢复。打包场景一次批准、一次写入，恢复后未重放，队列和草稿保留。测试覆盖命令参数、项目和 MCP 配置变化后旧授权失效。 |
| 生成式回复 | 真实窗口验证 60 个控件离屏重建、切换会话、重启恢复和回答变更后失效。近期面板只恢复数值选择。浅深色预览和 620、470、340 像素宽度检查通过。公式试算使用独立 Worker。 |
| 自定义交互 | [交互工具](inline-ui.md#自定义交互工具)在真实窗口里接收模拟助手回复。点击后才启动 QuickJS。用方向键和回车切换图形选项，草稿从 2 更新到 4，确认后才追加到已有文字，重置不影响输入框。本地工具跨两次启动恢复进度，需再次点击才会运行。读取项目的工具只保留内存状态。 |
| 项目关联 | 真实窗口在临时 Git 仓库中读取摘要并从回答打开右侧提交测试区，未自动执行命令。Go 联调另查无首次提交的仓库、文件内容等长改写、会话切换和历史回答。 |
| 桌面性能 | 900×600、1240×800 真实窗口动效测试通过。万行会话运行 120 秒，滚动 2,281 轮。输入到下一帧回调、滚动和流式输出帧间隔的 P95 均为 9 毫秒。另跑三轮离屏 WebKit 和 2,500 轮历史基准。未测整机从按键到屏幕显示的延迟。 |
| 任务回放 | `TestS5OfflineCodingHarness` 六项任务首次均完成，共 6 次介入、8 次工具调用、22,212 个模拟 token。结果只说明固定用例能走通，无法推断真实模型成功率。 |
| 窗口交互 | 离屏 WebKit 中英文各 14 个场景，覆盖输入法、焦点、会话、终端、浏览器、审批和合并确认。Chromium 另查分栏批注、双层输入区、草稿和设置。760×520 窗口下开启大字号后，修复了三个主题预览超出容器的问题。均在隔离的模拟宿主中运行。 |
| 键盘与显示 | Chromium 辅助功能树核对滑块名称，方向键调参后焦点保留，折线图可逐点查看、跳到首尾。模拟浅色、深色、高对比度、强制配色和减少动态效果，修复控件消失、数值重复和开关残留动效。后台真实窗口中，键盘启动、恢复与重置后的焦点符合预期。进程内检查只能读到 WebKit 的远程辅助功能容器，未验证 VoiceOver 朗读。 |
| HTML 文件预览 | 在后台真实窗口放大静态页面，复现输入框展开后遮住页尾 128 像素。修复后确认滚到末尾再展开能看见页尾，滚到中间再收起保持位置。 |
| 自动检查 | 本次 Versta 类型检查、151 项前端测试、生产构建和 Go vet 通过。带本地 Ogma 运行 Go 测试，含子测试通过 768 项，19 项按条件跳过，含需显式启用的真实账号、打包和迭代场景。面板及内核联调用例已运行。前一轮另查 view、client 并发和 Ogma 类型、构建、1,355 项测试、26 项脚本测试。 |
| 故障恢复 | `verify-s4.sh` 在隔离副本上完成全量 Go 并发检查、打包与切换，`verify-a13.sh` 连续两轮修改、备份和恢复均通过。另用同一份 Versta 源码生成不同测试标识的两个应用包，验证异常退出后仍可恢复原会话。本轮增加已发布的应用包到开发包的离线切换。 |
| 安装与维护 | 分别验证独立 Node 版和内置 Bun 版内核。Apple Silicon 应用临时签名、DMG、校验清单及离线更新清单测试通过。依赖清单由 `python3 scripts/license-inventory.py` 生成，仍需核对打包的 Bun 和原生二进制内含组件的许可。 |

### 安装、恢复和许可

- 对临时数据库设置 SQLite 页数上限，分别写入更大的交互进度、草稿和事件，三次均返回 SQLITE_FULL。重开后上次成功保存的进度、草稿和原有事件仍在，解除限制后可继续写入。未填满真实磁盘。
- 本次重新打包后，重复挂载、离线启动、异常退出和两个本地开发包间的切换。按打包输入中的包名和版本核对，Ogma 的 30 个包和 Web 主构建的 9 个包均能在许可清单找到。此检查不覆盖二进制内部的全部静态依赖。
- 在临时目录挂载并复制本地 0.3.15 DMG。应用、嵌入程序、磁盘映像和 SHA-256 校验通过。应用为临时签名。禁用对外网络、使用空 HOME 和仅含系统命令的 PATH，核对 Versta 命令行入口、Ogma 离线启动和内置 ripgrep 的 PCRE2 搜索。五个可执行文件的系统版本要求均不高于 macOS 13，未发现依赖 Homebrew 的动态库。
- 核对已发布的 [v0.3.14](https://github.com/shqingda/versta/releases/tag/v0.3.14) 和 [v0.3.15](https://github.com/shqingda/versta/releases/tag/v0.3.15) 完整包、清单和差分包的下载摘要。用 Versta 配置中的更新公钥和当前 MyGo 校验两份完整包与差分包的签名。离线应用 0.3.14 → 0.3.15 差分，结果与完整包逐文件一致，应用签名校验通过。未签发新更新。
- 分别用两份发布包创建会话和草稿，在隔离目录中模拟切换到开发包失败并恢复旧包，再切到开发包，确认能恢复原会话并继续一轮。开发包与 0.3.15 发布包版本号相同，二进制不同。测试只运行临时副本的后台进程，没有触发线上更新。
- 用 `sh scripts/verify-a7.sh /path/to/Versta.app` 复测异常退出，用 `bash scripts/verify-a10.sh /old/Versta.app /new/Versta.app` 复测离线切换。后者不带参数时用同一份 HEAD 构建两份测试包，仅检查切换流程。测试的失败回退不代表应用提供任意版本降级。
- 本地依赖清单含 153 项、166 份许可原文，另列三个未安装的可选 peer 依赖。安装包内的 `NOTICES.txt` 与构建后生成的原文清单一致。核对了 macOS 帮助菜单的五个入口，未提交反馈。仍需人工复核打包裁剪结果及内嵌组件的许可，见[隐私与恢复](data-and-recovery.md)。

### 交互性能复测

在临时 Git 项目运行 `node scripts/desktop-errors.mjs --journey --background --repeat=3`。使用模拟助手，计到内容进入窗口 DOM 后的第一次动画帧回调。三轮首条回复为 147–151 ms，打开右侧审阅栏为 299–307 ms，重新打开短会话为 41–43 ms。文件差异从列表可见到正文可见，改前单次 145 ms，移除首个文件的等待后为 56、72、65 ms。上述时间不含在线推理，样本量小。

| 测量项目 | 改前 | 改后 |
| --- | --- | --- |
| WebKit 显示交互工具时加载的 JS，未压缩 | 约 740 KB | 13.5 KB，点运行再加载 727 KB |
| WebKit 首次计算 | 17–21 ms | 17–22 ms |
| WebKit 同一工具连续计算 P50 / P95 | 14–15 / 15–16 ms | 1 / 2–3 ms |
| 双曲线图 100 帧静态渲染耗时中位数 | 144.48 ms | 25.28 ms |
| Git 摘要扫描 1,024 个新文件，单次分配 | 34,283,229 字节 | 743,040 字节 |
| 同一目录扫描耗时中位数 | 39.27 ms | 35.00 ms |

WebKit 使用生产版 Worker，三轮各 41 次。计算时间不含 React 渲染和调参等待。静态渲染使用 Bun 和 React，61 个点、两条曲线，七轮取中位。Git 采用 `go test ./host -run '^$' -bench '^BenchmarkPanelProject$' -benchtime=10x -count=5 -benchmem`。这些数字仅对应各自的测量范围。

本轮另用 `node scripts/desktop-errors.mjs --background --bench` 短测万行会话。输入到下一帧回调与滚动帧间隔 P95 均为 9 ms，流式输出帧间隔 P95 为 10 ms。尚未在最低配置上长测。

**一小时长测。** 在本轮代码改动前的 `d3a1df7` 上，用后台真实窗口对同一万行会话模拟流式更新与滚动。11:58:41 至 12:58:46 两次空闲采样相隔 3,605 秒，含末尾恢复到相同位置后静置的 5 秒。共 55,341 轮，120 次定时采样，进程正常退出。12:41:59 至 12:52:25 屏幕关闭，后台可能降频。开始时的短测中，输入到下一帧回调、滚动和流式帧间隔 P95 均为 9 ms，未全程测帧率。

宿主空闲 RSS 从 137,024 降至 59,088 KiB。宿主与同次启动的 WebKit 进程单次采样合计从 370,272 降至 225,952 KiB，符合空闲增长不超过 10% 的目标。该合计不含中途空闲退出的子进程。RSS 受系统回收和共享内存影响，无法据此排除全部泄漏。

针对本次改动另跑 30 秒万行会话，完成 572 轮。短测输入到下一帧回调、滚动与流式输出帧间隔的 P95 分别为 10、9、9 ms。用 `node scripts/desktop-errors.mjs --checkpoint --background` 复测自定义工具跨两次启动的保存、恢复、重置和键盘焦点。

### 真实模型验证

**1 月 1 日追加验证。** 用临时项目经 ACP v2 连接 Ogma，取得模型回复后将原文放进桌面窗口操作。仅回放交互内容，不重放写文件或命令。

- **Grok 4.7。** 本次 xAI 订阅请求成功。预先指定按接收方分别导出，只允许修改 `export.mjs` 和运行 `node verify.mjs`。独立复测确认财务模板收到 `user_id,amount`，报表服务收到 `userId,amount`，Git 仅列出指定文件。模型生成的面板从 13 依次减到 9、5、1、0，到 0 按钮禁用，加入草稿后重置到 13，草稿内容保留。这次没有单独触发 OAuth 续期，也没有使用外接的 Grok Build CLI。
- **GPT-6 Luna。** 自定义工具从 11 减到 8。关闭再启动应用，点击「恢复交互」从 8 继续，快速连点到 0 后停止，草稿数值一致。两次在线任务按 Ogma 记录的用量和当时的模型目录估算合计约 0.04 美元，未计没有用量回执的辅助请求，实际扣费以账单为准。
- **Qwen3.5-2B。** 在提示中去除固定示例数值，改用带上下限的计数控件后，有一条原始回复从 11 依次减到 8、5、2、0。模型省略了按钮名，应用按步长显示操作。之前出现过无效 JSON 和套用示例数字。临时模型已清理，安装包不含模型权重。

用 GPT-6 Luna 的同一条原文离线验证空闲恢复。默认设置下等到 Ogma 子进程退出，本地工具仍可从 8 减到 5 并保存，切换会话后发问可唤醒内核。另在临时测试包把空闲超时改为 7 秒，确认两次退出后切回原会话，列表行号变化仍恢复到 5，可继续减到 2 并追问。生产版超时保持 5 分钟。

**此前验证。**

Versta 通过 ACP v2 连接 Ogma，使用已登录的 OpenAI 账号和 `gpt-6-luna`。在临时项目中用合成任务发出 8 次请求，包含失败尝试和修正后的复测。共计 41,344 个输入、1,387 个输出 token。按当时 Ogma 模型目录中的输入和输出单价且不计缓存优惠，折合约 0.00483 美元。订阅实际结算以账号记录为准。

| 任务 | 验证方式与结果 |
| --- | --- |
| 英文计数器 | 首次返回无围栏的 JSON。调整提示示例后，在真实窗口重新提问，成功从 2 加到 6 并禁用按钮。加入草稿保留已有文字，重置不会修改草稿。 |
| 核对项目改动 | 早期回复重复确认或误用项目字段。加入无需生成程序的摘要入口后，真实窗口重新提问，点击才读取临时 Git 项目，显示分支、2 个文件、+3 −1，草稿和右侧审查一致。另回放失败脚本，确认仍可使用本机摘要和审查入口。 |
| 批处理队列 | 在 Go 联调中取得原始回复，原文回放到桌面窗口。逐次得到 8、6、4、2、0，最后禁用按钮，草稿同步。 |
| 报表并发估算 | 初次建议中的文字前后矛盾。复测给出正确建议，但原渲染器不接受文字指标。支持纯文本状态后，原样回放这条在线回复。并发 4、1、5、4 分别显示 352、160、416、352 MB 和 7.5、30、6、7.5 秒，只有并发 5 超预算。未实际导出。 |

回放使用模型原文，未改写 JSON 或脚本。两项在线操作、两项原文回放只能说明这些样例的表现，不能据此计算模型成功率。

**其他模型。** 此前 Pi SDK 返回错误，只记录了 0 token，无法追溯具体原因。直接调用 Ogma 时，xAI 在 OAuth 刷新阶段返回 HTTP 503，提示暂时无法验证订阅。当时未发出推理请求。

Versta 经 ACP v2 连接 Ogma，再由 Ogma 连接本机 MLX。使用临时项目、独立配置和 4 位量化模型。请求包含一个批处理模拟器，从 8 开始，每次减 2，到 0 禁用按钮，草稿同步剩余数。

- Qwen2.5-Coder-1.5B-Instruct 有时生成无效 JSON 或无响应的按钮。将两条可运行的原始回复放入真实窗口回放，批处理从 8 逐次减 2，到 0 仍能点到 −2，也没有生成草稿。另一条计数器能更新并追加草稿，但用户要求从 2 加到 6，模型套用了示例的 0–5，到 5 就禁用了按钮。
- Qwen3.5-2B 也出现了不符合协议的围栏、状态没有延续和错误的禁用条件。开启思考的一次被 Ogma 的重复推理检测中止，另一次重复生成后手动停止。单独用 Ogma 模型适配器缩短上下文后仍会发生格式和逻辑错误。

上述是针对小模型的定性检查。即使 JSON 合法且画面能显示，仍需核对初值、第一次点击、边界、草稿与用户要求是否一致。不能从局部通过推断其他模型的成功率。

可用 `sh scripts/verify-s6.sh "$(mktemp -d)" webkit` 复测 WebKit。去掉最后的 `webkit` 后用独立的 Chrome 配置逐项测试浅色、深色、中英文以及大字号窄窗。重测时需安装对应浏览器。

### 尚未实测

- xAI 订阅自动续期、各外部助手的真实授权和模型效果、个人开发者无提示任务测试。
- 最低支持机型的一小时稳定性、完整辅助功能走查和干净系统安装。可用 `VITE_VERSTA_SOAK_MS=3600000 node scripts/desktop-errors.mjs --bench --background` 复测长时窗口，脚本每 30 秒记录宿主、子进程及启动时识别的 WebKit 进程 RSS。
- 正式签名、公证和线上升级。当前应用为本地开发包，未发布。

## 历史记录

下面是各阶段当时的记录，不随代码更新。其中提到的 `GitStage`、`browser_extra.go`、`native_import.go`、`native_extensions.go` 和 Codex 原生历史接口从未接到界面，已在 2026-12-22 删除。

这份报告写到 2026-12-14，分三部分：[当前状态](#当前状态--2026-12-14)、[请在真实窗口里看](#请在真实窗口里看)和[早先的分阶段记录](#分阶段记录)。“通过”只指写明的检查方式。无头截图不能替代真实窗口，离线模型不能代表真实服务商。

## 当前状态 · 2026-12-14

### 新一轮 P6–P7 · 性能极限优化、双语修复与最终离线验收

基于 Versta 最新本地提交、`../acp-go` `914828f` 与重编后的 `../ogma/dist/ogma.mjs`（含 GitHub Copilot 设备码登录、`NO_COLOR=1` 测试修复、`_ogma/session/compact` 真实摘要返回、ACP 内联 SQLite 去除 Worker 线程、`models.json` 674 KB 外置按需解析及 ACP v1/重型扩展懒加载，待用户确认后提交）：

**P6 离线性能复测（`scripts/measure.sh`，同级 Bun，三次独立进程，系统缓存未清）**

| 指标 | P0 旧基线（旧编译版） | P6 优化前（同级 Bun） | **P6 极限优化后（同级 Bun）** | 变化 |
|---|---|---|---|---|
| `db_open` / `ready` | — | `2.36 / 2.69 ms` | **`2.24 / 2.72 ms`** | 稳定 |
| `acp_init` | `96.94 ms` | `176.78 ms` | **`81.60 / 83.95 / 88.21 ms`（中位 `83.95 ms`）** | 比优化前快 **2.1 倍（-52.5%）**，优于 P0 |
| `providers`（无静态目录，实时 RPC） | `114.16 ms` | `192.39 ms` | **`107.87 / 110.67 / 115.82 ms`（中位 `110.67 ms`）** | 比优化前快 **42.5%**，优于 P0（启用静态目录约 `2.66 ms`） |
| `repeat`（重复查列表） | `0.43 ms` | `0.76 ms` | **`0.18 / 0.19 / 0.19 ms`（中位 `0.19 ms`）** | **快 4 倍（-75%）**，内存缓存命中 |
| `session`（启动至建会话） | `119.93 ms` | `204.79 ms` | **`114.62 / 117.58 / 123.76 ms`（中位 `117.58 ms`）** | 比优化前快 **42.6%**，优于 P0 |
| `reply`（启动至完整离线回复） | `156.34 ms` | `240.27 ms` | **`150.76 / 154.17 / 161.89 ms`（中位 `154.17 ms`）** | 比优化前快 **35.8%**，反超旧编译版 P0 |
| `TestLongSession`（2,500 轮打开） | `3 ms` | `3–4 ms` | **`3 ms`** | 零回归 |
| 跳至首条消息 | `88 ms`（P0 改后 `41 ms`） | `45 ms`（6 patches / 1056 KB） | **`33 / 34 / 35 ms`（中位 `34 ms`，1 patch）** | 比 P0 原基线快 **2.6 倍（-61%）** |
| `ogma` RSS（含 Bun ~35 MiB 共享代码段） | `100.3 MiB` | `116.9 MiB` | **`90.8 / 93.5 / 97.0 MiB`（中位 `93.5 MiB`）** | **狂降 `-23.4 MiB`（-20%）**，低于 P0 基线 `~7 MiB` |
| `go_test` RSS | — | `54.8–56.3 MiB` | `55.5–57.8 MiB` | 稳定 |

- **极限优化手段**：
  - **Ogma 侧**：ACP 无头模式内联 SQLite（`OGMA_INLINE_STORAGE=1`）彻底省去第二个 Bun JS VM Worker 线程与 `structuredClone` 开销并限定 `PRAGMA cache_size=-2000`；`models.json`（674 KB）改为外置按需 `JSON.parse`；懒加载 ACP v1、MCP 与重型扩展模块（`initialize` 不再加载 `@ogma/runtime`/`@ogma/provider`）；跳过 Bun 无效的 `enableCompileCache()`；空闲触发一次 `Bun.gc(true)` 归还启动临时堆。
  - **Versta 侧**：启动 Bun 启用 `--smol` 并关闭 JSC DFG/FTL 优化编译器（`BUN_JSC_useDFGJIT=0`、`BUN_JSC_useFTLJIT=0`，省去 ~15–20 MiB 编译器内存）；`listProviders` 缓存首次查询结果；`EventsBefore` 与 `LoadToward` 支持单次批量拉取（最高 16,000 事件）并跳过中间帧 patch；`view.Item` 零反射快速 diff（`fastTexter`）免除 5,000 条消息重复 `json.Marshal`；`reloadResourcesAsync` 在 Ogma 已运行时改为同步刷新消除技能切换竞态。
- **英文界面双语修复**：修复 `Settings.tsx` 与 `Look.tsx` 缓存旧语言函数引用导致切换英文后设置侧栏/标题仍显示中文的问题，并补齐 P1–P5 所有硬编码中文（`General.tsx`、`FileContextMenu.tsx`、`Changes.tsx`、`FileView.tsx`、`SessionMenu.tsx`、`DeleteSession.tsx`、`Entries.tsx`、`view/commands.go`、`view/shortcuts.go`）的双语切换。
- **Ogma `NO_COLOR=1` 清理**：`../ogma/tests/tui-markdown-parity.test.ts` 已在 `beforeAll`/`afterAll` 隔离 `NO_COLOR`，`NO_COLOR=1 pnpm exec vitest run tests/tui-markdown-parity.test.ts` 3/3 通过。

**P7 全量离线验收命令（全部通过）**
- `VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...`（15 个包全部通过）
- `go vet ./...`
- `bun run typecheck && bun run test && bun run build:web`（前端 3 个测试文件 11 项全部通过）
- `(cd ../ogma && pnpm exec vitest run tests/model-catalog-parity.test.ts tests/api-key-providers-parity.test.ts tests/tui-markdown-parity.test.ts tests/acp-v2.test.ts)`（4 文件 37 项通过）
- `(cd ../acp-go && ACP_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...)`（6 个包全部通过）

**明确未验证（需用户真机/发布阶段确认）**：真实窗口多进程抢锁、系统休眠常驻唤醒、真实菜单栏交互、真实外部 CLI（Codex / Grok Build / Pi / OpenCode）与在线 OAuth（含 GitHub Copilot）、正式更新签名私钥（缺失）、Apple 公证、GitHub 在线更新下载与其它 Mac 实机安装。

### 新一轮 P5 · 独立本机后台与搜索/界面修复

基于 Versta `4deab4c` 完成 P5 离线项及用户反馈修复：
- **独立本机后台（默认关闭）**：`daemon/server.go` 实现同用户 0600 Unix Domain Socket 服务端与 `SocketKernel` 客户端，复用 JSONL 协议，支持协议版本握手、陈旧 Socket 探测清理与优雅彻底退出（`RequestShutdown`）；`daemon/logrotate.go` 实现 `runtime.log` 按大小自动轮换；`cmd/versta/daemon.go` 与 `cmd/versta/main.go` 接入 `--daemon` / `--quit-daemon`；`proto/settings.go`、`view/settings.go`、`General.tsx` 增加默认关闭的常驻开关。
- **后台 PTY 终端托管与租约控制**：`daemon/terminal_hub.go` 实现后台 PTY 托管、有界滚屏缓冲重连读取，以及 `ClaimControl`/`ReleaseControl`/接管租约。
- **用户反馈修复**：`4deab4c` 修复展开文件底部白块（文件树灰底贯通到底、输入框归左）及审核提交说明玻璃胶囊样式；`view/panes.go` `searchProjectFiles` 在 Git 仓库走 `git ls-files -co --exclude-standard` 并统一过滤 `.gocache`、`node_modules`、`dist`、`build`、`target`、`__pycache__` 等缓存/依赖目录。

**已跑检查**：`VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...` 全部通过（含 `daemon` Unix Socket 重连/版本拒绝/日志轮换/PTY 滚屏与租约测试及 `view` 文件搜索排除测试）；`go vet ./...`、`bun run typecheck`、`bun run test`（11 项）、`bun run build:web` 通过。**未验证**：真实窗口常驻退出重开、真实菜单栏交互与系统休眠。下一步进入 P6（性能收尾与代码清理）与 P7（最终验收）。

### 新一轮 P4 · 开发工作空间与工具 + Ogma GitHub Copilot + P1–P4 日常主力离线验收

基于 Versta `5458fc2` 完成 P4 离线项与 Ogma 侧 GitHub Copilot 订阅登录（`../ogma` 已重编并验证通过，待用户确认后提交）：
- **Ogma 侧 GitHub Copilot**：`../ogma/packages/provider/src/oauth/github-copilot.ts` 实现 RFC 8628 设备码登录与 Copilot Token 交换/刷新，注册至 `providers.ts` 与 `models.json`；Ogma 全部 188 个测试文件及 `pnpm build` 通过。
- **工作树与 Git 工具**：`host/workspace_tools.go` 实现项目级工作树总览（含 dirty/ahead/kept 状态）、保留标记保护与安全清理、独立 `GitStage`/`GitUnstage` 与 `CommitPreviewFingerprint`（校验 HEAD/索引/工作区状态）。
- **文件与系统集成**：`view/panes.go` 将只读文本预览上限提至 512 KiB 并支持图片预览；`view/workspace_actions.go` 与 `FileView.tsx` 增加图片另存副本、访达定位（`RevealInFinder`）、选择应用打开（`OpenWithApp`）和按目录开终端（`OpenTerminalIn`）。
- **浏览器增强与 Agent 桥接**：`view/browser_extra.go` 实现浏览历史、建议、逐条清除、下载记录、分类清理、HTTP 失败快照（状态码/标题/正文）及需显式授权的 `AgentBrowserAction`。
- **扩展、LSP 与长期记忆**：`view/workspace_actions.go` + `host/workspace_tools.go` 实现技能创建/移除、`.versta/formatters.json` 写入、LSP 自动发现、独立项目诊断（`go vet`/`tsc`/`cargo check`）及项目/全局长期记忆（`MEMORY.md`）读写。

**P1–P4 日常主力离线验收**：使用重编后的 `VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs"` 跑通全部 Go 竞态测试（覆盖任务派发、审批、多工作树、暂存提交指纹、长会话搜索/附件/备份恢复、四底座模拟 CLI、浏览器快照与诊断）、`go vet ./...`、`bun run typecheck`、`bun run test`（11 项）、`bun run build:web`，并核对无头 Chrome 浅深色文件面板截图。**未验证**：真实窗口、真实 GitHub Copilot 在线登录及外部真实 CLI。下一步进入 P5（独立本机后台）。

### 新一轮 P3 · Agent 能力与外部接入（Versta 侧）

基于 Versta `2aa4f92`（Ogma `e50d12d`、acp-go `914828f` 未改）完成 Versta 侧 P3 离线项：
- **Codex 专用协议升级**：`ogma/codex.go` 接入三档权限与 `collaborationMode: plan`；`ogma/codex_native.go` 实现原生历史分页/读取、原生分叉/压缩、子线程列表与控制（`steer`/`stop`）、独立代码审查（`review/start`）、Goal/预算（`thread/goal/set`）与额度查询（`account/usage`）。
- **Grok Build / Pi / OpenCode v2 专用接入**：`ogma/external.go` 统一分发四底座与通用 ACP v2；`ogma/grok.go` 实现权限参数、只读计划约束、`/goal` 预算与 `_x.ai/billing`；`ogma/pi.go` 实现 `pi --mode rpc` 与带路径/大小/行数校验的只读 JSONL 历史解析；`ogma/opencode.go` 实现 v2 版本校验与 `opencode acp` 接入。
- **CLI 诊断、去重导入与扩展写入预览**：`view/engines.go` + `Engines.tsx` 探测四底座路径、版本与显式能力标签；`host/store/store.go` `FindSessionByRemoteID` + `ogma/native_import.go` 防止原生历史重复导入；`host/native_extensions.go` 提供基于内容哈希的版本校验预览与原子写入。
- **子代理任务图与主代理切换**：`view/transcript.go` + `ToolEntry.tsx` 渲染 `run_tasks` 任务图；`view/service_composer.go` 新增 `SetAgent`。

**已跑检查**：`VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...` 全部通过（含 `ogma/p3_adapters_test.go` 模拟 Codex CLI、Pi JSONL 与配置哈希校验测试，总计 39.3s）；`go vet ./...`、`bun run typecheck`、`bun run test`（11 项）、`bun run build:web` 通过；无头 Chrome 核对浅深色截图。**未验证**：真实 Codex / Grok Build / Pi / OpenCode CLI 进程、真实 OAuth 及 Ogma 侧 GitHub Copilot 登录（需先确认是否修改 `../ogma`）。下一步进入 P4。

### 新一轮 P2 · 日常使用体验

基于 Versta `5d301d6`（Ogma `e50d12d`、acp-go `914828f` 未改）完成 P2 全部离线项：
- **项目分组、概览与搜索**：`Sidebar.tsx` 按项目分组折叠并持久化；`view/fresh.go` + `App.tsx` 空会话展示最近提交和文件明细；`host/store/search.go` `SearchScoped` + `client/history.go` + `view/service_palette.go` 支持项目范围搜索和游标分页。
- **斜杠命令、详略、摘要与导出**：`view/slash.go` 补齐 `/effort`、`/mode`、`/worktree`、`/export`、`/stop`、自定义命令及 MCP 提示词与 `$1`/`$ARGUMENTS` 展开；`General.tsx` 与命令面板支持显示详略三档（简洁/标准/详细）；`view/rewind.go` + `ogma/session_ops.go` 支持 `summarize_before`；`Entries.tsx` 支持压缩摘要展开与步数耗尽继续按钮；`view/service_session.go` + `SessionMenu.tsx` 支持 Markdown 直接另存。
- **输入框与引用增强**：`Composer.tsx` 支持空输入框按 ↑ 找回上条消息、图片缩略图、不支持图片模型发送前提示与 `@`/技能彩色标记；`Entries.tsx` 支持已发送图片缩略图与大图预览；`view/service_composer.go` `SearchFiles` 补充目录、会话、子代理与 MCP 资源候选。
- **模型、快捷键与设置搜索**：`view/fresh.go` + `view/service_composer.go` 支持跨账号模型列表、收藏/最近优先排序与偏好持久；`view/commands.go` 补齐详略/防休眠/通知快捷切换；`view/shortcuts.go` + `web/src/shortcuts.ts` 补齐不冲突快捷键 `⌘U`、`⌘;`、`⌃⇧\``；`Settings.tsx` 支持按设置用词全文匹配。

**已跑检查**：`VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...` 全部包通过（含 `ogma` 端到端 38.8s）；`go vet ./...`、`bun run typecheck`、`bun run test`（11 项）、`bun run build:web` 通过；无头 Chrome 实际核对浅色和深色会话及新会话概览截图。**未验证**：真实窗口、系统通知权限引导与真实多账号服务商。下一步进入 P3。

### 新一轮 P1 · 可靠性与数据安全

基于 Versta `5444ec7`（Ogma `e50d12d`、acp-go `914828f` 未改）完成 P1 全部离线项：
- **升级前备份与单实例锁**：`host/store/recovery.go`（`prepareUpgrade` 使用 `VACUUM INTO` 落盘再重命名）、`host/store/lock.go`（`LockRuntime` 独占运行锁）。
- **请求去重与跨重启回执**：`ClaimCommand` 按请求 ID + 参数 SHA-256 摘要先落盘再执行，保留写库失败内存回执与未确认回执核对（`UnseenReceipts` / `Acknowledge`）。
- **草稿冲突、队列改写与并发控制**：`SaveDraft` 事务内校验预期版本；队列支持按 ID 原位改写与整体恢复（`ogma/queue.go`、`Cards.tsx`）；统一嵌套目录互斥（`overlaps`）与总并发上限设置（`MaxConcurrent`）。
- **普通文件附件持久化**：`proto.Image.IsImage()` 区分图片与普通文件，`view/attach.go` 支持普通文件持久化（总上限 10 MiB），`ogma/turn.go`、`external_acp.go`、`codex.go` 分别格式化非图片附件，`host/electron_backup.go` 支持导入带普通文件附件的 Electron v1 备份。
- **项目数据移除与繁忙终端协调**：`view/sidebar.go`、`view/terminal.go`、`DeleteSession.tsx` 增加项目移除确认、繁忙终端检测与关闭协调，保留磁盘源码文件。
- **旧数据救出与遗留采纳恢复**：`host/legacy.go`（Stratum 只读会话导入、Electron 旧笔记/草稿只读与分片导出）、`host/legacy_adoption.go`（遗留采纳冲突只读检查、解决、完成与 `HEAD`/`MERGE_HEAD` 校验安全中止）、`view/legacy.go`。
- **错误分类与详情复制**：`proto/errors.go` 分类错误并给出安全恢复动作（未知写操作不建议自动重试），`Entries.tsx` 展示分类标签、恢复按钮与详情复制。

**已跑检查**：`VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...` 全部包通过（含 `ogma` 端到端 40.3s）；`go vet ./...`、`bun run typecheck`、`bun run test`（11 项）、`bun run build:web` 通过；无头 Chrome 实际核对浅色和深色主界面及设置页截图。**未验证**：真实窗口、真实多进程抢锁、真实用户旧库与外部服务商。下一步进入 P2。

### 新一轮 P0 · 离线性能

本轮从 Versta 05a0e6b、Ogma e50d12d、acp-go 914828f 开始。迁移表已给 79 个缺口标明阶段或取舍。Versta 的 go vet、带 VERSTA_E2E_OGMA 的全部 Go 竞态测试、前端类型检查、测试和构建通过。兄弟仓未改。

运行 `scripts/measure.sh /绝对路径/Versta.app`，只执行包内 Ogma 和临时数据库的 Go 测试，不开客户端。无参数使用同级 Ogma 的 dist。旧包可先用 `bun scripts/provider-catalog.ts "$PWD/../ogma" > /tmp/versta-catalog.json`，再给测量命令设置 `VERSTA_PROVIDER_CATALOG=/tmp/versta-catalog.json` 模拟新包目录。此次用同一旧包和同版新生成的目录做对照。旧包 121.55 MiB，Ogma 86.66 MiB，DMG 38.20 MiB。

| 指标（ms，三次独立进程，系统缓存未清） | 改前 | 改后 |
|---|---|---|
| 启动至服务商列表 | 118.78 / 114.16 / 113.26 | 2.70 / 2.66 / 2.60 |
| 再读列表 | 0.43 / 0.45 / 0.42 | 0.30 / 0.33 / 0.37 |
| 启动至建会话 | 124.90 / 119.93 / 118.94 | 117.26 / 115.00 / 115.59 |
| 启动至完整离线 echo 回复 | 161.70 / 156.34 / 156.57 | 153.70 / 153.68 / 152.06 |
| 2,500 轮首次打开（Go 视图） | 3 / 3 / 3 | 4 / 3 / 3 |
| 跳至首条消息 | 99 / 86 / 88 | 41 / 40 / 42 |

改前 ACP 初始化中位 96.94 ms，首次账号 RPC 11.85 ms。此前单次 1,246 ms 未复现，原因未知。新包从同一份 Ogma 源码生成静态登录方式，缺目录时走原 RPC，动态账号仍需等待 Ogma。长距离跳转按距离取最多 2,000 个事件，普通翻页仍取 400。Ogma 回复后 1 秒 RSS 改前 100304 / 100256 / 100384 KiB，改后 100096 / 100032 / 100768 KiB，无明显变化。采样后脚本另加 accounts 检查点。未测新包安装、冷磁盘、真实 PATH、桌面首屏、总内存、真实服务商和渲染。

### 此前独立复核快照

| 仓库 | 代码版本 | 状态 |
|---|---|---|
| Versta | `68aee7d` | 本地新增半截回复测试。功能代码仍是 `2667d32`，本地记录的 `origin/main` 是 `0e37e95` |
| Ogma | `e50d12d` | 已推送 |
| acp-go | `914828f` | 已推送 |

三仓重构（R0–R6）已结束，接手看[交接](handoff.md)，进度看[路线图](ROADMAP.md)。重构之前的接手卡已删除，以本文为准。

**12 月 14 日独立复核**：下列 10 项修复在表中写明的范围内成立。复核只核对了本地 Git 记录，未联网确认远端和 `159ec3b` 的历史 CI 结果。未打开真实应用。无头 Chrome 复查了浅深色的长对话和菜单，设置页和断线提示的截图来自上次验收。

| 问题 | 怎样验证的 | 还没验证 |
|---|---|---|
| 长对话滚动时，输入框下方漏出正文 | 无头 Chrome，浅色和深色 | 真实窗口 |
| 中途退出后，会话一直显示“进行中” | TestServeEndsInterruptedTurns | 强制结束真实的 Versta |
| 设置里的 MCP 服务器和技能开关不起作用 | TestMCPServersReachOgma、TestSkillToggleReachesOgma，连真实 Ogma 进程 | 远程 MCP 登录、钥匙串 |
| 项目插件带来的 MCP 服务器无法启用 | TestTrustPluginMCPServer 验证授权和撤销。另用临时测试确认授权后 Ogma 能调用插件工具 | 设置页里点一遍 |
| 设置里的 hooks 不执行，项目 hooks 没有先征得同意 | `50ded29`。TestHooksRun、TestHooksRunInTurns、TestProjectHooksNeedTrust 验证执行、拦截、授权和改命令后重新授权。同一项目内，事件、匹配规则和命令相同的 hook 共用授权 | 真实窗口 |
| 断线后不说明操作结果，部分操作查不到结果 | `41e70af`。TestOutcomesAreTold 模拟重连，核对提示。TestReceiptsNeverLoseACommand 验证写库失败时仍能从内存查回执 | 真实窗口里提交、推送或改设置时断线再重连 |
| 两个菜单同时打开、项目筛选关不掉、按 ↑ 跳错一项 | 无头 Chrome 先复现再复查，按键规则有单元测试 | 真实窗口 |
| Ogma 崩溃后工具一直转圈 | TestOgmaCrashDuringRunAndApproval 强制结束真实 Ogma 进程，修复前失败 | 真实窗口里的显示 |
| Ogma 崩溃后，已显示的半截回复重开后消失 | [TestOgmaCrashKeepsPartialReply](../ogma/stage3_e2e_test.go) 发 `slow`，收到 `working` 后强制结束 Ogma，再重开数据库读取会话历史。`2667d32` 的父版本丢失回复，当前版本恰好保留一份 | 真实窗口重开会话后的显示 |
| 后开的 Versta 把前一个的回合标为中断 | TestSecondVerstaLeavesTurnsAlone 和 TestIfAlone 在同一进程中打开同一份数据库，前者修复前失败 | 真的开两个应用 |

“停下一轮后排队消息消失”经 TestQueueSurvivesStopAndCrash 验证是误判，消息一直留在队列里。

**完整检查**：Versta 补测试后，`go vet`、带 `-race` 的全部 Go 测试、前端类型检查、11 项前端测试和构建通过。Go 测试使用 acp-go `v0.1.0`、真实 Ogma 子进程和离线模型。换用本地 acp-go `914828f` 后复跑了表中相关 Go 测试，也都通过。acp-go 自身的竞态测试和离线 Ogma 联调通过。

复查用下面的命令。不带 `VERSTA_E2E_OGMA` 时端到端测试会被跳过，几秒就“通过”不算数。

```sh
VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...
go vet ./... && bun run typecheck && bun run test && bun run build:web
(cd ../acp-go && ACP_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test -race -count=1 ./...)
```

### Ogma 的 NO_COLOR 问题

在 `../ogma` 的 `e50d12d` 上，环境里有 `NO_COLOR=1` 时，`pnpm check` 有 2 项 Markdown 测试失败，1210 项通过，随后没有运行脚本测试。录制的预期结果含终端样式转义码，实际输出省去了这些样式。可在 Versta 目录复现并对照：

```sh
# 单独复现两项失败
(cd ../ogma && NO_COLOR=1 pnpm exec vitest run tests/tui-markdown-parity.test.ts)
# 仅对这次检查移除 NO_COLOR，1212 项测试和 26 项脚本测试全部通过
(cd ../ogma && env -u NO_COLOR pnpm check)
```

这是本次复核发现的测试环境依赖，尚未修复。未修改 Ogma。

### 还没完成

- **更新签名私钥**：`mygo.config.ts` 指向的文件仍不在本机。找回或重新生成由用户决定，没有它不能发布可更新的版本。
- **从未验证**：真实账号和模型、真实 Codex 和第三方 ACP、Apple 公证、从 GitHub 下载更新、在别的 Mac 上安装。
- **Bun 漏读请求**：修复已在 Ogma `aa7332d`，没有在高负载下复测。用户要求不做压测，日常使用再出现时再查。
- **重构后没有重新打包**：P5 的安装、升级和长会话耗时都是重构前测的。

### 已知限制

- 断线后待查的操作只记在内存里，Versta 整个退出后不会再查。
- 两个 Versta 共用一份数据时，其中一个崩溃，它没结束的回合要等全部退出、再次打开后才会标为中断。

## 长时任务验收 · 2026-12-24

真实 Grok 4.7（low 档）在同一个会话里从空文件夹做「山隅」咖啡馆的预约与库存系统，应用是当时的开发版，窗口在后台。

| 项目 | 标准 | 实测 |
|---|---|---|
| 有效工作 | ≥ 80% | 61.3 分钟里 54.0 分钟在执行（88%），后 36 分钟是 94%；空档来自测试脚本的切换和采样 |
| 交付 | 每阶段通过隐藏验收 | 22 轮里 19 轮有收尾说明，2 轮是测试主动停止，1 轮是主动杀进程；最终 22/22 |
| 流式输出时打字 | 95% < 50 ms，卡顿 < 200 ms | 平时 p95 2–12 ms，最长卡顿 21 ms；关窗后刚重开时有一次 635 ms，修复内存后复测为 9 ms |
| 打开长会话 | ≤ 500 ms，不跳动 | 227–277 ms，停在底部 |
| 点停止 | ≤ 1 s | 窗口开着时 48–81 ms；关窗时测得 1.8–2.0 s，含系统对隐藏页面的放慢 |
| 越跑越慢 | ≤ 1.2 倍 | 未变慢，最后一次采样 p95 2 ms |
| 关窗 2.5 分钟 | 任务、进度、草稿都在 | 通过 |
| 强制结束 Agent | 能接着做 | 0.5 s 内提示，继续后完成数据迁移 |
| 内存 | 预热后不持续上涨 | 最初未通过，每分钟涨约 3–24 MB；修复后关窗高速输出到约 1,600 条，1 分钟内稳定在 60–63 MB |

内存上涨的原因：每多一步，整个会话的顺序表都会重发一遍，1,600 条时每次约 40 KB，系统为每条长消息单独留一块内存。现在只发变化的部分（`view.Splice`）。

锁屏期间的打字和打开耗时不可信（系统会放慢后台页面），没有计入。

**没有验证**：真实休眠再唤醒；`preventSleep` 默认关闭，无人看管时 Mac 仍可能休眠。成品网页有一处前端错误：没选人数时提示“座位不够”，且提示不会消失，接口验收没有查出。

## 请在真实窗口里看

由用户运行 `scripts/demo.sh`，它只用离线模型和演示数据。看过后在“结果”里写日期和现象。

| 操作 | 应该看到 | 结果 |
|---|---|---|
| 发几条消息，把对话滚长 | 输入框下方不露出正文 | |
| 打开模型菜单，再点权限菜单 | 只剩后一个 | |
| 点两次项目筛选 | 打开，再关上 | |
| 发 `slow`，再发 `hello`，然后停止 | `hello` 留在队列里，能发送或删除 | |
| 发 `slow`，直接退出应用，再用同一条命令打开 | 会话不再显示“进行中”，并说明被打断 | |
| 在设置的扩展页添加一个项目 hook，再改动项目里的 hooks 文件 | 改动后的命令要先启用才执行 | |

## 分阶段记录

以下是重构之前的记录，测试名仍然有效，数字没有重测。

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

这一节是当时的原文。其中 Ogma 的修复后来已提交并推送。

环境：Apple 芯片 Mac，macOS 27.2，Versta 0.1.0，Ogma 0.4.0（`bc26e9e`），MyGo v1.0.0-beta.10，Bun 1.4.5。

- **键盘**：无头 Chrome 走查 14 个界面，每个停靠点可到达且有名称，菜单可用键盘打开、选择、关闭并还回焦点。选项组只占一个 Tab 停靠点，用方向键选择。真实 WebKit 未测，那里要在系统设置开启「键盘导航」，Tab 才会停在按钮上。
- **长会话**：打开 2,500 轮会话 3–5 ms，跳到首条消息 82–86 ms。8 万条消息全库搜索 2–166 ms，会话内搜索 68–126 ms。页面切换到已载入 5,000 项的会话 26–34 ms，滚动每帧中位 16.7 ms、最长 23 ms。用 `BenchmarkLongHistory` 和 `TestLongSession` 复测 Go 部分，页面数字来自无头 Chrome。
- **安装与升级**：在独立克隆里用临时密钥、另一个应用标识、独立 HOME 和隐藏窗口打包。从磁盘映像装 0.1.0，经本机更新源升到 0.1.1 并自动重启，会话标题和草稿保留，签名校验通过。更新包改动一个字节即被拒绝，仍留在 0.1.0。应用 124 MB，磁盘映像 38 MB，更新包 53 MB。
- **打包的 Ogma**：除 TestPlanReviewAndResume 偶发超时外，`./ogma` 端到端测试用打包后的程序通过。
- **偶发卡死**：请求已写入 Ogma 的标准输入，Bun 没有读出，界面一直等待。加负载时 Bun 约 1% 的测试出现（240 次中 3 次），Node 320 次未出现。Ogma 已改为不暂停输入（`acp-serve.ts` 的 `flowingInput`），新增 4 项单元测试，ACP 测试 65 项、`./ogma` 端到端测试在默认运行时和 Bun 下各跑一遍通过。**没有在高负载下复测，不能说已消除**。

未验证：正式密钥签名的更新、Apple 公证、差分更新、从 GitHub 下载更新、别的 Mac、真实窗口。打包的 Ogma 不含 `node-pty` 和 `playwright`：终端用 Bun 自带的实现，不受影响。浏览器工具默认关闭，在 Ogma 配置里打开 `browser.enabled` 后会因缺 `playwright` 报错。

- **文件页**：只读和文件内查找。TestFindLines 验证匹配位置，无头 Chrome 验证 ⌃F、⌘F、⌘G、上下跳转、Esc，以及全选文字与原文一致。最大化时会话标题和侧栏按钮保留。真实窗口未测。

- **浏览器页**：用隐藏窗口和本地测试页验证，能打开禁止嵌入的网页，前进后退、站内跳转、切换标签、打不开时的提示和重试、下载、清除数据都正常，网页拿不到应用接口。TestWebAddress 验证网址和搜索的区分。未在可见窗口里看过遮挡、动画跟随和焦点，也没有打开过真实外部网站。网页里的弹窗和上传文件还不支持。改成每个标签一个网页后又跑了一次隐藏窗口：来回切换没有新的请求，后退历史还在，⌘T 后键盘焦点回到应用页面，关闭和清除会释放网页。TestWebPane 验证只有没见过的标签才载入。

- **终端设置**：隐藏窗口里读到 244 个字体，没有 `LANG` 时中文输出正常，空闲终端直接关闭。TestBusy 用真实 shell 验证空闲、前台程序和后台任务。十四个主题和字体搜索只看过无头 Chrome。选中即复制、Option 作为 Meta 没有在真实窗口里试过。

- **标签条、按下反馈、对比度、按块重做**：无头 Chrome 看过浅色、深色和增强对比度，逐帧记录新建、切换、关闭标签没有跳动。按块撤销再重做用真正的 Ogma 测过（TestChangesOfOneTurn）。真实窗口未看。

验收记录写明已验证范围。无头截图不能替代真实 WebView，模拟响应不能代表服务商实测。
