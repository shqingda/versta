# Versta 内联界面与文件预览

## 接入 LoomKit

LoomKit 是公开仓库 [shqingda/loomkit](https://github.com/shqingda/loomkit)，在 `package.json` 中固定到一个提交，`bun install` 会自动获取，CI 和发布流程不需要额外步骤或凭据。前端直接读取它的 TypeScript 源码。

升级时先推送 LoomKit，再修改 `package.json` 中的提交并执行 `bun install`，然后将 `node_modules/loomkit/prompt.txt` 复制到 `ogma/loomkit-prompt.txt`，供 Go 嵌入。

联调本地改动时执行 `./scripts/link-loomkit.sh`，默认使用 `~/Projects/loomkit`，也可以把仓库路径作为第一个参数。脚本用本地仓库替换已安装的版本并同步提示词。修改提示词后重新运行脚本并重编译 Go。用 `rm node_modules/loomkit && bun install` 恢复固定版本，提示词有变化时一并还原。

新消息使用 `loomkit` 围栏，历史 `versta-ui` 围栏仍可读取。Versta 负责提供格式说明、渲染 Markdown、配色（`web/src/styles/loom.css`）和草稿操作，LoomKit 负责校验、逐步显示、计算与交互。运行前端测试会核对提示词和结构兼容性。

## 使用示例

在会话里试试“帮我估算三天两晚的预算，人数和车票等级可以调”。是否使用组件由 agent 决定，格式说明写明了适用场合，并要求写代码和改文件时不用。

格式说明的提供方式见 `ogma/inline_ui.go`，记录里的用户消息保持不变：

- Ogma 通过 ACP 的 `systemPrompt`，Claude 和 Pi 通过 `--append-system-prompt`，每次启动都带上，压缩上下文不影响。用户在设置里自己写了这个参数时不添加。
- Codex 和其他 ACP agent 随首次提问单独附一段文字，Versta 发起的压缩之后再附一次。`/` 开头的命令和 Codex 目标不附。请求中写明 `loomkit` 或要求用交互图表时会再附一次。

用户可调整参数、切换方案，再将选择追加到现有草稿。追问按钮同样只写入草稿，都由用户自行发送。选择只在组件挂载期间保留。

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
- 组件和上限见 LoomKit 的 README。式子由自带的解析器计算，只认数字、输入的 id、四则运算、比较和少量函数，不执行代码。组件只呈现文本和本地控件，无脚本、网络请求或工具执行能力。
- HTML 静态预览使用不许脚本的 sandbox、CSP 和元素及属性过滤，仅保留内联样式和部分内嵌位图。依赖外部文件、脚本或内联 SVG 的页面可能不完整。SVG 文件单独用 img 加载。文件文本限 512 KiB，位图限 10 MiB，diff 每侧限 2 MiB。无完整快照的局部编辑沿用文本差异。
- 整合时同时更新 Go 协议、视图和 web 绑定。用目标版本的生成器核对 web/src/mygo.ts。桌面验收时检查长回复中已选项保持、草稿追加与手动发送、恶意 HTML 无导航或联网，以及未提交、分支基线和轮次变更里的新增、修改和删除。

## 运行 HTML 页面

回复里的卡片和文件页的“运行”按钮都会在浏览器面板打开页面。`host/pages` 为每个文件夹开一个只监听 `127.0.0.1` 的端口，首次打开时启动，退出时关闭。访问需要一次性口令换来的 cookie，并校验 `Host`。只读该文件夹，隐藏文件和指向外面的符号链接返回 404，页面本身可以联网。标签保存的是 `file://` 路径，每次加载再换成当时的端口。

未打开过的页面，卡片只用不运行脚本的静态缩略图，打开后换成真实截图。文件改动后每秒检查一次并刷新，标注期间暂缓。

标注工具 `cmd/versta/annotate.js` 注入到独立的 `WKContentWorld`，页面脚本读不到也不能伪造结果。完成后截图和元素信息进入当前会话的输入框，不自动发送。

## Agent 试用网页

内核在 `127.0.0.1` 开一个 MCP 服务（`ogma/page_tool.go`），每个会话有自己的口令，只有一个工具 `page`。会话建立时交给各个 agent：Ogma 和 ACP 用 `mcpServers`，Codex 用线程的 `config`，Claude Code 用 `--mcp-config`。Pi 不支持。用户自己有名为 `versta` 的服务器时不添加。Ogma 会把 MCP 工具收起来，系统提示里告诉它搜索 `versta_page`。

每一步以 `page.ask` 事件发给窗口，窗口做完用 `page.answer` 回复，40 秒没有回复就算失败。真正的页面是窗口边缘外的 `WKWebView`（`cmd/versta/agent_page_darwin.go`），每个会话一个，闲置 10 分钟释放。它不保存数据，没有用户的登录状态，主页面只能去本机地址，摄像头和麦克风一律拒绝。关窗后仍可用，Versta 完全退出后会告诉 agent 没有浏览器。

读取和操作的脚本 `agent_page.js` 在独立的 `WKContentWorld` 里运行，`agent_errors.js` 在页面自己的环境里收集报错。点击前会检查目标是否被遮住或禁用。键盘和鼠标是脚本发出的事件，不是系统输入，所以测不了输入法、原生菜单和文件选择框。

真实应用里的回归用例：`node scripts/desktop-errors.mjs --preview --background`，覆盖卡片、运行、刷新、标注、静态预览底部、输入框高度和交互界面。设置 `VERSTA_TEST_SHOTS=<文件夹>` 可保留截图。
