# Versta 内联界面与文件预览

## 在 Versta 里维护 LoomKit

LoomKit 从 `shqingda/loomkit` 0.3.0 的 `12821c55cc88a7879cd5a68e37ef4b84c30e6d8b` 并入 Versta。解析、计算、React 渲染、样式与测试在 [web/src/loomkit](../web/src/loomkit) 一起维护。安装、构建和发布无需单独获取 LoomKit。

修改协议时，同步更新 [core.ts](../web/src/loomkit/core.ts)、渲染组件和 Go 嵌入的[基础提示词](../ogma/loomkit-prompt.txt)、[试算工具提示词](../ogma/loomkit-tools.txt)及[交互工具提示词](../ogma/loomkit-app.txt)。执行 `bun run test src/loomkit src/agentPanel.test.ts` 核对格式、示例和旧消息。修改提示词后重新编译 Go。

新消息使用 `loomkit` 围栏，历史 `versta-ui` 围栏仍可读取。Markdown、主题配色（`web/src/styles/loom.css`）和草稿操作由应用提供。

## 使用示例

先问“每个导出任务占 64 MB，基础占用 96 MB，4 个并发用多少内存？”，再要求“让我调并发数和每个任务的内存，比较总占用”。提示词引导助手先直接回答，反复比较时再按需生成控件。文件变更、执行计划、审批和测试状态沿用 Versta 原有入口。

格式说明的提供方式见 `ogma/inline_ui.go`，记录里的用户消息保持不变：

- Versta 在 ACP v2 初始化时通过 `capabilities._meta["dev.ogma/extensions"].intelligentUI` 提供版本列表 `[1]`。Ogma 确认版本 1 后，Versta 会在新建和恢复会话时追加试算工具说明。基础组件和交互工具由 Versta 渲染，所有接入方式共用同一套格式。回答沿用普通 Markdown 流，历史只存一份回答。
- Ogma 通过 ACP 的 `systemPrompt`，Claude 和 Pi 通过 `--append-system-prompt`，每次启动都带上，压缩上下文不影响。用户在设置里自己写了这个参数时不添加。
- Codex 和其他 ACP agent 随首次提问单独附一段文字，Versta 发起的压缩之后再附一次。`/` 开头的命令和 Codex 目标不附。请求中写明 `loomkit` 或要求用交互图表时会再附一次。

生成过程中可先调整已显示的参数。围栏完整且校验通过后，选择和追问才能追加到草稿，由用户自行发送。长会话里，离屏回复可以卸载，返回时按消息和面板恢复选择。Go 为已完成且入库的回答生成基于会话、事件序号和原文的标识。页面按标识和面板位置在本机缓存最近修改的 256 个面板的数值选项，以便重启后恢复。缓存不含回复正文、计算结果、草稿或权限，内容修订后不复用，不可写时只在内存中保留。恢复选择不会触发试算或发送。

以下结构可以出现在 agent 回复的普通 Markdown 段落之间。一个回复可含多个独立界面。

```loomkit
{"title":"套餐总价（元）","blocks":[
  {"type":"figure","icon":"🍱","text":"按人数计算，不含配送费"},
  {"type":"range","id":"people","label":"人数","min":1,"max":10,"value":4},
  {"type":"bars","labels":["基础","升级"],"values":["people*20","people*35"],"unit":"¥"},
  {"type":"tabs","labels":["基础","升级"],"panels":[
    [{"type":"text","text":"含主食"}],
    [{"type":"table","rows":[["项目","数量"],["主食","1"],["饮料","1"]]}]
  ]},
  {"type":"flow","labels":["选套餐","核对人数","确认预算"]}
]}
```

- 仅识别 agent 消息顶层、独占一行的三反引号围栏。生成中写完一个组件显示一个，已调整的参数保持不变。结束后仍未完成、无效或不支持的结构沿用 Markdown。文件、用户输入、思考和工具输出不触发交互。
- 单个面板 JSON 限 24,000 个 UTF-16 代码单元，每组最多 24 个组件。表达式最多 200 个字符，只认数字、输入的 id、四则运算、比较和少量函数。基础组件只呈现文本和本地控件。需要自定义逻辑时使用下方的 `app`。
- HTML 静态预览使用不许脚本的 sandbox、CSP 和元素及属性过滤，仅保留内联样式和部分内嵌位图。依赖外部文件、脚本或内联 SVG 的页面可能不完整。SVG 文件单独用 img 加载。文件文本限 512 KiB，位图限 10 MiB，diff 每侧限 2 MiB。无完整快照的局部编辑沿用文本差异。
- 整合时同时更新 Go 协议、视图和 web 绑定。用目标版本的生成器核对 web/src/mygo.ts。桌面验收时检查长回复中已选项保持、草稿追加与手动发送、恶意 HTML 无导航或联网，以及未提交、分支基线和轮次变更里的新增、修改和删除。

## 自定义试算工具

助手能在同一个面板里组合原有输入、标签页、分栏和 `tool`。下面是一个按内存预算筛出可行并发数、再找最大值的工具。假设基础占用 96 MB，每份工作额外占用 64 MB，最高 8 份。352 MB 时可开 4 份，降到 160 MB 时改为 1 份并显示提示。结果是估算。

```loomkit
{"title":"内存试算","blocks":[
  {"type":"range","id":"budget","label":"内存上限","unit":"MB","min":160,"max":608,"step":64,"value":352},
  {"type":"tool","v":1,"steps":[
    {"id":"fits","over":8,"where":"96+64*x<=budget","map":"x"},
    {"id":"best","over":"fits","initial":0,"reduce":"max(acc,x)"}
  ],"outputs":[
    {"type":"metrics","items":[{"label":"并发数","value":"best"}]},
    {"type":"text","when":"best<2","text":"当前内存只能串行处理"}
  ]}
]}
```

- 只有点击「运行试算」后，当前工具才开始计算。调参会取消旧计算，停止调整 60 毫秒后重算。离屏卸载、历史重开或程序变化后需要重新点击。
- 按顺序定义 `value` 标量、`map` 映射和 `reduce` 归约。`over` 为整数时从 1 取到指定值，也接受数值数组或先前生成的序列名。`x` 为当前项，`where` 在映射前筛选，`acc` 从 `initial` 起累积。输出按 `when` 条件选择文本、指标、表格、折线图或条形图。
- 只将工具定义和公式引用的数值传给独立 Worker。解释器不执行 JavaScript，不提供网络、命令、文件和宿主接口。输出再次校验，只接受展示数据。试算不能生成按钮、授权或下一段程序。
- 每次输入和输出各限 16 KiB，最多 32 个数值输入、24 步、每个序列 100 项、2,048 次公式求值、8 组输出。序列共享 1,024 个双精度数的固定工作区（8 KiB），浏览器自身的 Worker 开销另计。每个窗口最多同时跑 4 个 Worker，单次限 1 秒。出错或超限只终止当前工具，保留文本、参数和草稿。

## 自定义交互工具

需要记住多次操作、动态改布局或绘制专用图形时，助手可以在一条回复中给出一个顶层 `app`。例如，要求“给我一个能逐批处理 8 个模拟任务的交互面板，每批两个”。点「运行交互工具」后，每点一次「处理一批」，余量和草稿同步变化。点「加入草稿」才追加文字，重置工具不会撤销输入框里的编辑。

```loomkit
{"title":"分批处理模拟","blocks":[
  {"type":"app","v":1,"source":"let n=state.n??8;if(event.id==='run')n=Math.max(0,n-2);return {state:{n},view:[{type:'metrics',items:[{label:'剩余任务',value:n}]},{type:'button',id:'run',label:'处理一批',disabled:n===0}],draft:'还剩 '+n+' 个任务'}"}
]}
```

- `source` 是同步 JavaScript 函数体。每次运行都接收上次返回的 `state`、当前 `event`、外层数值 `inputs` 和可选的 `project`。返回 JSON 对象，包含 `view` 数组，可带 `state` 和纯文本 `draft`。初次状态是空对象。只有校验通过的结果才替换上一帧。
- 事件类型有 `init`、`refresh`、`inputs`、`click` 和 `change`。点击附带 `id`，编辑附带 `id` 和 `value`。连续编辑同一个输入会合并，点击之前的编辑先结算。
- [组件格式](../web/src/loomkit/appTree.ts)支持行、列、自适应网格、文本、指标、表格、条形图、折线图、文本输入、下拉、开关、滑块和按钮。[画布](../web/src/loomkit/appDrawing.tsx)接受矩形、圆、线、绝对坐标路径和文字，使用主题颜色。可点选图形需提供唯一的 `id` 和 `label`，方向键移动焦点，回车或空格选择。
- 每次计算新建 QuickJS 虚拟机，不接入文件、命令、网络、DOM 或桌面接口。源代码限 16 KiB，输入 32 KiB，输出 64 KiB，状态 12 KiB，草稿 4 KiB。最多 96 个节点，每幅图最多 128 个图元。堆限 4 MiB，求值预算 150 毫秒，整个 Worker 超过 2 秒终止。每个窗口最多并行两个。离屏卸载时停止运行，在当前对话视图内保留最近 24 份结果，重新挂载需点击恢复。程序重启后不恢复自定义状态或授权。

只有需要工作区数据时才在 `app` 上声明 `"project":true`。默认 `project` 为空。用户点击「读取项目摘要并运行」后，[宿主](../view/panel_project.go)提供提交和分支、变更文件数、增删行数、计划完成数和总数，以及最近提交测试状态（无记录、通过、失败、需复测）。文件名、文件内容、命令和凭据不传给工具。超出读取上限时拒绝返回不完整的统计。

工具内部的按钮只产生局部事件。加入草稿、审查改动和查看提交测试由 Versta 提供，要求当前会话最新完成的回答。使用项目摘要前会再核对工作区版本，变化后需要刷新。审查与测试沿用右侧栏，运行测试仍需用户确认命令。

## 运行 HTML 页面

回复里的卡片和文件页的“运行”按钮都会在浏览器面板打开页面。`host/pages` 为每个文件夹开一个只监听 `127.0.0.1` 的端口，首次打开时启动，退出时关闭。访问需要一次性口令换来的 cookie，并校验 `Host`。只读该文件夹，隐藏文件和指向外面的符号链接返回 404，页面本身可以联网。标签保存的是 `file://` 路径，每次加载再换成当时的端口。

未打开过的页面，卡片只用不运行脚本的静态缩略图，打开后换成真实截图。文件改动后每秒检查一次并刷新，标注期间暂缓。

标注工具 `cmd/versta/annotate.js` 注入到独立的 `WKContentWorld`，页面脚本读不到也不能伪造结果。完成后截图和元素信息进入当前会话的输入框，不自动发送。

## Agent 试用网页

内核在 `127.0.0.1` 开一个 MCP 服务（`ogma/page_tool.go`），每个会话有自己的口令，只有一个工具 `page`。会话建立时交给各个 agent：Ogma 和 ACP 用 `mcpServers`，Codex 用线程的 `config`，Claude Code 用 `--mcp-config`。Pi 不支持。用户自己有名为 `versta` 的服务器时不添加。Ogma 会把 MCP 工具收起来，系统提示里告诉它搜索 `versta_page`。

每一步以 `page.ask` 事件发给窗口，窗口做完用 `page.answer` 回复，40 秒没有回复就算失败。真正的页面是窗口边缘外的 `WKWebView`（`cmd/versta/agent_page_darwin.go`），每个会话一个，闲置 10 分钟释放。它不保存数据，没有用户的登录状态，主页面只能去本机地址，摄像头和麦克风一律拒绝。关窗后仍可用，Versta 完全退出后会告诉 agent 没有浏览器。

读取和操作的脚本 `agent_page.js` 在独立的 `WKContentWorld` 里运行，`agent_errors.js` 在页面自己的环境里收集报错。点击前会检查目标是否被遮住或禁用。键盘和鼠标是脚本发出的事件，不是系统输入，所以测不了输入法、原生菜单和文件选择框。

真实应用里的回归用例：`node scripts/desktop-errors.mjs --preview --background`，覆盖卡片、运行、刷新、标注、静态预览底部、输入框高度和交互界面。设置 `VERSTA_TEST_SHOTS=<文件夹>` 可保留截图。
