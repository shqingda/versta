# Versta 内联界面与文件预览

## 接入 LoomKit

LoomKit 是公开仓库 [shqingda/loomkit](https://github.com/shqingda/loomkit)，在 `package.json` 中固定到一个提交，`bun install` 会自动获取，CI 和发布流程不需要额外步骤或凭据。前端直接读取它的 TypeScript 源码。

升级时先推送 LoomKit，再修改 `package.json` 中的提交并执行 `bun install`，然后将 `node_modules/loomkit/prompt.txt` 复制到 `ogma/loomkit-prompt.txt`，供 Go 嵌入。

联调本地改动时执行 `./scripts/link-loomkit.sh`，默认使用 `~/Projects/loomkit`，也可以把仓库路径作为第一个参数。脚本用本地仓库替换已安装的版本并同步提示词。修改提示词后重新运行脚本并重编译 Go。用 `rm node_modules/loomkit && bun install` 恢复固定版本，提示词有变化时一并还原。

新消息使用 `loomkit` 围栏，历史 `versta-ui` 围栏仍可读取。Versta 负责选择提示时机、渲染 Markdown、主题和草稿操作，LoomKit 负责校验、分段与交互。运行前端测试会核对提示词和结构兼容性。

## 使用示例

在会话里试试“请用交互图表比较每人 20 元和 35 元的套餐，让我调整人数并比较总价”。也可在请求中写明 `loomkit`。只有像这样明确要求用交互图表、卡片或界面回答，或写明 `loomkit`、`versta-ui` 时，Versta 才给当前请求附加格式说明，原始用户消息保持不变。“比较”“图表”“交互”这类普通词不触发，以免写代码时干扰 agent。是否使用组件、提供哪些数据由 agent 决定。用户可调整参数、切换方案，再将选择追加到现有草稿，检查后自行发送。选择只在组件挂载期间保留。

以下结构可以出现在 agent 回复的普通 Markdown 段落之间。一个回复可含多个独立界面。

```loomkit
{"title":"套餐总价（元）","blocks":[
  {"type":"figure","icon":"🍱","text":"按人数计算，不含配送费"},
  {"type":"range","label":"人数","max":10},
  {"type":"bars","labels":["基础","升级"],"values":[20,35]},
  {"type":"tabs","labels":["基础","升级"],"panels":[
    [{"type":"text","text":"含主食"}],
    [{"type":"table","rows":[["项目","数量"],["主食","1"],["饮料","1"]]}]
  ]},
  {"type":"flow","labels":["选套餐","核对人数","确认预算"]}
]}
```

- 仅识别 agent 消息顶层、独占一行的三反引号围栏。闭合且校验通过后渲染。生成中显示进度提示，结束后仍未完成、无效或不支持的结构沿用 Markdown。文件、用户输入、思考和工具输出不触发交互。
- 单块 JSON 最多 24000 个 UTF-16 码元，数组长度 1 至 16，普通字符串最多 500，图标最多 12。选项卡不能嵌套。表格首行为表头。滑块从 1 到 max（2 至 1000 的整数），影响后续条形图，也传入选项卡。图表值范围为 0 到 10¹²。组件只呈现文本和本地控件，无脚本、网络请求或工具执行能力。
- HTML 静态预览使用空权限 sandbox、CSP 和元素及属性过滤，仅保留内联样式和部分内嵌位图。依赖外部文件、脚本或内联 SVG 的页面可能不完整。SVG 文件单独用 img 加载。文件文本限 512 KiB，位图限 10 MiB，diff 每侧限 2 MiB。无完整快照的局部编辑沿用文本差异。
- 整合时同时更新 Go 协议、视图和 web 绑定。用目标版本的生成器核对 web/src/mygo.ts。桌面验收时检查长回复中已选项保持、草稿追加与手动发送、恶意 HTML 无导航或联网，以及未提交、分支基线和轮次变更里的新增、修改和删除。
