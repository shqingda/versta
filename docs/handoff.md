# 交接（2026-12-24）

给接手的编码 agent（Codex、Claude Code 等）。先读完本文，再读 [ROADMAP](ROADMAP.md)（进度和还没验证的）和 [README](../README.md)（目录和架构）。[feature-gaps.md](feature-gaps.md) 是和旧版的逐项对照。需要查 Ogma 缺口的编号（B1、B6 等）时看 [kernel-swap.md](kernel-swap.md) 2.3 节，那份文档的其余部分是换内核之前写的，已经过时。

## 1. 给接手 agent 的提示词

整段复制给新会话，工作目录设为 `~/Projects/versta`：

```text
你接手 Versta：macOS 上的桌面编码 agent，Go 后端加 React 界面（MyGo 的系统 WebView），
默认内核是同级目录 ../ogma，通过 ACP v2 连接（SDK 在 ../acp-go），另可接外部 CLI。

先读 docs/handoff.md 全文，再读 docs/ROADMAP.md 和 README.md。
读完用几句话告诉我你理解的现状和第一步，然后直接开始，不用等我确认。

开工前先看最近一次 CI（gh run list --branch main -L 1）。每完成一项跑完整检查并分别在本地提交。

必须遵守：
- 用中文回复，写短，说白话。没验证的事直接说没验证，不编造测试结果。
- Versta 可以本地提交。Ogma 每次提交前都要先问我。每次推送前必须问我。两个仓库都改了时先推 Ogma。
- 不要使用真实账号测试。不要打开或操作真实的 App 窗口，不要抢鼠标和焦点。用无头浏览器截图检查；
  要看真实窗口时，请我运行 scripts/demo.sh。
- 状态和逻辑写在 Go，React 只负责显示。
- 界面要统一：先找有没有现成的样式，没有充分理由不要新造一种。
  每个界面改动都要看浅色和深色两种截图。
- 命令面板和搜索保持即时。保留两侧收展、最大化还原和右栏标签切换动画。不要装饰性的字母块、图标块。
- git add 只写具体文件名。做完的设计稿、计划和临时文件删掉，不留在仓库或电脑上。
- 不跑占满 CPU 的压测。不主动开 PR，用户要推送时直接推 main。
```

## 2. 现在的状态

最新版本是 0.3.11（2026-12-27）。发布步骤见 [README](../README.md#release)，各版内容见[更新记录](../CHANGELOG.md)。

| 仓库 | 怎么被用到 |
| --- | --- |
| `versta` | 主干是 `main`，状态看 `git log origin/main..` 和 `gh run list --branch main -L 1` |
| `ogma` | CI 和发布都用 `scripts/ogma.ref` 里写的提交。要带上 Ogma 的新改动，先推 Ogma，再改这个文件 |
| `acp-go` | 按 `go.mod` 里的版本，现在是 `v0.1.0` |

三个都在 `~/Projects`。`versta-electron` 是旧版，只作参考。更早的原生界面叫 Stratum，代码在 `git show 0f4f6ec^:app/…`。

### 计划

计划就是一份清单：批准后逐条完成，全部走完就结束，不验证、不复核、不判断对错。0.3.3 做过的执行器、独立审查和验收已按用户要求整套删除，不要加回来。卡片只有标题、进度、步骤和「批准」「暂停」「继续」。

### 还没做的

- `ogma` 测试包跑得慢，还没查原因。

### 早先做完的

- 换成 Ogma 内核，旧 Go 内核已删除（tag `legacy-go-kernel`）。
- 窗口打开变快：设置窗口从约 430 毫秒降到约 95 毫秒，主窗口从约 750 毫秒降到约 255 毫秒。是在不显示的真实 WKWebView 里量的。原因是 React 的 Suspense 占位至少停留 300 毫秒，所以懒加载一律用 `web/src/part.tsx`，**不要用 `Suspense`**。
- 骨架屏：`web/src/components/Bones.tsx`。数据可能晚到的地方都要有，超过 150 毫秒才出现，没有动画。
- 侧边栏贴边。悬浮样式和它的设置在 2026-12-27 去掉了，用户要的是分界清楚。
- 工具栏按钮统一，后来整体改版，见下一节。

### 没有验证的

- 0.3.3 的这些只有自动测试，没有在真实窗口里试：附件拖放和粘贴、断线时编辑草稿、退出提醒、工具运行 90 到 180 秒不误报、「缺少结束事件」提示、重启后继续发送排队消息。
- 红绿灯在 52 高的标题栏里只按尺寸算过，没有在真实窗口里看。
- `feature-gaps.md` 是对照代码写的，没有把旧的两版运行起来逐项试。

## 3. 界面约定

Versta 有自己的一套外观，2026-12-27 起完全不用 Apple design（玻璃、胶囊、弹簧）。目标是让人专注：**一次只有一件事在说话**。

1. **一种形状**：控件圆角 8，面板和菜单 10，输入框 14。没有药丸和正圆，状态图形除外。
2. **一处在动**：只有对话里正在做的那一步会转，其余状态是静止图形。进出场只有淡入和 6px 以内的位移，不缩放、不回弹。
3. **一种颜色有含义**：彩色只给等你处理、出错、差异和「完全访问」，其余黑白灰。
4. **分界清楚**：只有左侧导航是灰底（`--side`），对话、概览和右侧面板都是白底。区域之间、代码和输出的外框一律用 1px 的 `--edge`，列表里行与行之间才用更淡的 `--sep`。盖在页面上的东西一律用 `.raised`：实色、细边、淡阴影。
5. **没用到就退后**：说明状态的（输入框下面那排、计划、排队、改动数）是平的，指上去才有底色；快捷键指到那一行才显示。

- 工具栏按钮用 `<span className="gcap">` 里放 `<button>`，每个 30×30，平放，没有底和分隔线。以前是玻璃胶囊，不要加回来。
- 计划和排队相邻时并成一块灰底（`.task-card:not(.review)` 和 `.queue`），上面只有输入框是亮的。
- 标题栏高 52，实色，下面一直有细线。改高度时 `trafficLights`（`cmd/versta/main.go`）要跟着改。
- 概览：右边放得下完整宽度的输入框时是固定的一栏（`with-overview`），放不下就是悬浮卡片（`over-overview`），由 `useNarrow` 判断。输入框的宽度不能因为它变窄。
- **面板放大时的输入框**（`dock/Tuck.tsx`、`tuck.css`）：短线、胶囊、输入框是同一个形状，状态在 `.win[data-tuck]`。只有鼠标离开不收；有草稿、没发出去或等用户决定时停在胶囊，不抢光标。收起时审批卡的数字键和 Esc 不起作用，免得回答看不见的东西。面板要留的空间写在 `--foot`；浏览器页的网页是盖在最上层的 `WKWebView`，要一次让出位置，不能跟着动画逐帧改。
- 内容区里的小图标按钮用 `.ib`，文字按钮用 `.cbtn`，下拉用 `.popup`，分段选择用 `.seg`。
- 颜色、尺寸、动画时长只改 `tokens/tokens.json`，再跑 `go generate ./theme`。
- **图标**只有一种线宽，由 `base.css` 的 `svg.lucide` 统一定，不受大小影响，别处不要再写 `stroke-width`。
- **状态图形**（进行中、完成、失败、等待、跳过、要你回答、暂停）只用 `State.tsx`，计划、子任务、后台命令和侧栏都是它。
- 名称和状态之间不用「·」，账号和套餐除外：并列用 `clauseSeparator` 或 `listSeparator`，「名称：内容」用 `labeled`。
- 面板收展、折叠和当前步骤用 `--dur-settle` 和 `--ease-settle`，不回弹。拖动面板时允许超出边界一点（`PanelDivider.tsx` 的 `soften`），所以宽度限制写在 `--left-pref`、`--right-pref` 上，不写在拖动中的值上。
- **动画**：高频操作不加（命令面板包括搜索时、设置页切换、会话切换）。有空间关系的可以有（侧栏收起、浮层弹出、折叠展开）。

**按钮只用这几档**：
- 图标按钮 `.ib`：普通 30（图标 17），小号 24（图标 14）。行内、标题旁、消息下面、标签栏旁的都是小号，名单在 `base.css` 的一条规则里，不要在别处另写宽高。
- 文字按钮 `.cbtn`：普通 30，小号 26。下拉 `.popup` 28，带底色的 `.popup.box` 26。
- 工具栏和看大图的按钮 30，圆角 8。设置按钮用平的 `.ib`。
- 输入框里的 ＋ 和发送是 32，附件上的删除是 20，标签上的关闭是 16，它们跟着所在的框走。
- 一组单选项或标签页用 `Controls.tsx` 的 `Choices`：Tab 只停一次，方向键选择。`Segmented` 已用它。
- ⇧Tab 只在输入框里切换权限模式，别处是往回走。
- 检查器最大化时，会话标题栏左半边（侧栏按钮、标题）留在原位，右半边隐藏。
- 右侧面板（`web/src/components/inspector/`）：标签一行（`PanelStrip.tsx`，高 `--bar`），说明一行（40），正文，有事才有底部。四种内容都用 `Pane.tsx` 搭，不要另写工具栏。标签的顺序、关掉后转到哪个都在 Go（`view/tabs.go`），按项目文件夹分开；`front` 换到某一类，会顶掉空的新标签页。目录按钮统一用 `ListButton`，面板窄于 560 时目录盖在正文上。黑色按钮同时只有一个：有意见时是「发给 Agent」，否则是「提交」。
- 文件页：说明行是路径，文件名加重。文件只读，⌘F／⌃F 在文件内查找，由 Go 的 `FindInFile` 计算匹配。点击处显示光标并点亮所在行，方向键可移动（`FileView.tsx` 的 `useCaret`，按选区自己画，因为只读文字浏览器不显示光标）。
- 网页：地址栏一直在，输入的不是网址就用 Google 搜索（`view/webpane.go`）。网页由盖在窗口上的独立 `WKWebView` 显示（`cmd/versta/webpane_darwin.go`），页面只报告留空的位置（`BrowserTab.tsx` 的 `Room`）。它永远在页面上层，所以菜单和弹窗盖到时会先隐藏它。每个标签有自己的 `WKWebView`，第一次显示时才建，切走只是隐藏，不重新载入，关闭标签时释放。⌘T 走系统菜单，网页有焦点时也能用，打开新标签页。⌘W 关当前标签，只剩变更时才关面板。主线程和状态循环不能互相等待，对它的操作都走队列。
- 标签条自己量宽度（`data-tight`）：放不下时没选中的收成图标，仍放不下才横向滚动。终端按位置编号，只剩一个就是 1。
- 带信息的小字用 `label2`，`label3` 只给快捷键提示、行号和占位文字。行和小按钮按下时用 `press` 颜色，在 `motion.css` 里统一写。
- 终端主题在 `terminal.css`，名字和分组在 `view/terminal.go`，两边一起改。字体列表在第一次点开时才读（`fonts_darwin.go`，约 0.15 秒，之后用缓存）。提示符的图标（starship 等）由 `web/src/fonts.ts` 里列出的字体补上，用的是用户装好的，应用不带图标字体。关闭终端时只有前台程序或后台任务在跑才询问（`Shell.Busy`）。
- 侧栏按项目分组，下面依次是对话、稍后、已归档。等你处理的会话不单列，留在原位，只用行尾的图形表示；项目收起时图形显示在项目名那一行。只有一个项目时，它的名字就是列表标题。工作树里的会话归到原项目（`projectDir`），同名项目后面写上级文件夹（`projectNames`）。`⌘1…9` 的顺序（`visibleSessions`）要和侧栏一致。
- 变更列表可能有上千个文件：差异由页面在文件快进入视野时用 `Versta.ReadDiff` 来要，Go 只算一次（`makeDiff`）；页面只画视野附近的差异，其余留等高空位。二进制和超过 2 MB 的文件不传内容（`host.TextDiff`）。
- 撤销一块改动后，6 秒内可以点“重做”放回去（`changes.redoHunk`，由 Ogma 的 `amend` 写回撤销前的文本）。
- `/` 和 `@` 列表最多露出八行半，其余滚动，名字不换行。

## 4. 做事的规矩

- 用中文回复，写短、说白话。
- 可以在本地提交，**推送前先问用户**，每次都要重新问。Ogma 的改动提交前也要问。两个都改了时先推 Ogma，再把 `scripts/ogma.ref` 改成新提交，否则 Versta CI 测的仍是旧的。
- **不要自己打开或操作真实的 App 窗口**。
- 不用用户的真实账号测试，用 `scripts/demo.sh` 的假账号。
- ACP 用 v2。v1 已有的保留，不新增、不修改。
- OAuth 的 originator 和 xAI 的 referrer 必须是 `versta`。
- 用户会在同一个目录里跑 demo，工作区要随时能构建。

## 5. 检查

提交前都要通过。环境变量要写在同一行，漏了它，和 Ogma 对接的测试会直接跳过：

```bash
bun run typecheck && bun run test && bun run build:web
```

```bash
go vet ./... && go build -o /dev/null ./cmd/versta && VERSTA_E2E_OGMA=$HOME/Projects/ogma/dist/ogma.mjs go test ./...
```

改了文案（`locales/*.json`）或 `view.Versta` 的方法后跑 `go tool mygo generate`。改了 Ogma 后先在 `../ogma` 跑 `pnpm build`。

看界面：`bun run dev:web` 后在无头浏览器里打开 `?scene=busy`，名字见 `view/scenes_test.go`，右侧面板是 `panel` 开头的几个；设置窗口是 `?scene=settings-general&window=settings`。

## 6. 前六项的做法（都已完成，留作设计依据）

这节记录最初的设计要求，当前实现以代码为准。

### 第 1 项：工具栏按钮（已被第 3 节的新外观取代）

用户的要求：不论是按钮组还是单个按钮，**外轮廓的高度和宽度都要对齐、一致**。同一侧的按钮放进一个胶囊，中间用细线隔开。

- 每个图标按钮都是 36×36 的格子：一个是 36 宽的圆，两个是 72 宽的胶囊。现在组里每格是 40（左右内边距 12 加图标 16），所以和单个的对不齐。改 `base.css` 的 `.gcap > button`：宽 36、内边距 0。
- （已改：改动数现在是平的 `.popup`，不是胶囊；概览打开时不显示。）改动数（+12 −4）单独一个胶囊，高 36，宽度随文字，左右内边距 12。在 `App.tsx` 的 `Toolbar` 里把它从 `SessionMenu` 的 `children` 移出来，放到前面，自成一个 `gcap lg`。
- 检查所有出现的地方：侧边栏顶部、主窗口左右两侧、定时任务、设置窗口的前进后退、扩展页的加号、右侧面板的页签。用 `getBoundingClientRect` 量，高度都是 36，中线都在工具栏正中。

### 第 2 项：侧边栏悬浮／贴边（悬浮已去掉）

用户觉得之前悬浮的侧边栏更有感觉，要求两种都保留、可以切换。**默认悬浮。**

- 旧的悬浮样式在 `git show 57b7f68^:web/src/styles/layout.css`，`57b7f68` 还改了 `forms.css`、`motion.css` 和 `tokens.json`（`inset` 8、圆角 `sidebar` 14、模糊 `sidebar` 30）。
- 用户以前对悬浮版外圈的意见：外圈可以有背景，但要和谐自然、不抢戏，边缘要对齐。窗口背景必须不透明。
- 设置的接法：`proto.Settings` 加 `Sidebar`（`""` 悬浮，`"flush"` 贴边），再改 `view/settings.go` 的视图、参数和校验，`view/model.go` 和 `view/project.go` 的 `AppView`，`web/src/prefs.ts` 写到 `data-sidebar`，`Settings.tsx` 的 `Look` 里加一个 `Segmented`。然后跑 `go tool mygo generate`。
- CSS 用变量区分两种（离边距离、圆角、内边距），不要写两份样式。主窗口和设置窗口（`.swin`）都要跟着变，收起动画的位移也要算上离边距离。
- `index.html` 里 React 启动前的静态框架也要是对的样子，否则打开时会跳一下。
- 命令面板加「侧边栏改为贴边」「侧边栏改为悬浮」，只显示当前用得上的那一条，用 `when` 判断。

### 第 3 项：自己的 UI 组件

用户希望扩展出一套 UI。现状：**没有用任何第三方组件库**，按钮、菜单、开关、弹窗都是手写的 React 加 CSS，只有图标来自 `lucide-react`。共用组件只有 `Controls.tsx` 里的 `Toggle`、`Select`、`Row`、`Segmented`，其余是各处直接写 class（`.ib` 18 处、`.cbtn` 31 处、`.pop` 12 处、`.pi` 27 处），所以容易走样。

- 建议继续自己写，不引入第三方库：外观要跟第 3 节走。
- 第一批组件：`ToolGroup`／`ToolButton`（随第 1 项做）、`Button`、`IconButton`、`Menu`／`MenuItem`、`Popover`、`Sheet`、`Field`。
- 只提供少数几种尺寸，高度和圆角全部来自 `tokens.json`。逐个替换，每替换一种就对比前后截图。
- 最好有一页把所有组件的各种状态列在一起（浅色和深色），方便检查是否一致。
- 菜单和弹窗顺便补上键盘操作和焦点管理。

### 第 4–6 项

1. **换账号**：`proto.Settings.Fallback` 只是个开关；Ogma 的 `fallback` 要的是最多 4 个 `provider/model`（指定账号写 `provider@account/model`），说明在 `../ogma/docs/specs/acp-ogma-extensions.md` 第 154 行附近。需要在 `ogma/server.go` 里按用户的账号算出备选，设置改变和账号增减时都重新发送。实际切换后的通知 `_ogma/session/fallback` 已经接好了。
2. **消息跳转**：`proto.SearchHit` 有 `Seq`，`view/palette.go` 没有用它，行的 ID 只有会话。长会话只渲染看得见的消息，所以要先加载到那一条再滚动。会话内查找（⌘F）也会用到这套跳转，一起设计。
3. **命令面板**：全在 `view/palette.go`，要求见 `feature-gaps.md`。

## 7. 容易踩的坑

- 审批的 `reason` 和 `command` 必须放在 `_meta["dev.ogma/extensions"]` 下。直接放在 `_meta` 下会被忽略，**执行的是原命令**。
- Ogma 的权限模式只存在内存里。新建、恢复、分叉、压缩、回退之后都要重新设一次。
- Ogma 空闲 5 分钟会退出，下次用到时再启动。
- Go 里的空列表要传 `[]`，传 `null` 会被界面当成“还在读取”。
- 从 Dock 打开时 PATH 要另外读（后台进行，只有 Ogma 等它）。
- 只有 `ogma/` 能引用 acp-go；`view/` 不能引用 mygo。有测试守着。

## 8. 要用户决定的

- 网页版要不要（旧版 Versta 有）。越早定越省事。
- 目标模式和 token 预算，应当由 Ogma 做。
