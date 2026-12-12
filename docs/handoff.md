# 交接（2026-12-12）

给接手的编码 agent（Codex、Claude Code 等）。先读完本文，再读 [feature-gaps.md](feature-gaps.md)（还差什么，按顺序排好了）和 [README](../README.md)（目录和架构）。需要查 Ogma 缺口的编号（B1、B6 等）时看 [kernel-swap.md](kernel-swap.md) 2.3 节，那份文档的其余部分是换内核之前写的，已经过时。

## 1. 给接手 agent 的提示词

整段复制给新会话，工作目录设为 `~/Projects/versta`：

```text
你接手 Versta：macOS 上的桌面编码 agent，Go 后端加 React 界面（MyGo 的系统 WebView），
唯一的内核是同级目录 ../ogma，通过 ACP v2 连接（SDK 在 ../acp-go）。

先读 docs/handoff.md 全文，再读 docs/feature-gaps.md 和 README.md。
读完用几句话告诉我你理解的现状和第一步，然后直接开始，不用等我确认。

先问我工具栏按钮选哪种形式（docs/toolbar-options.png 的 A/B/C/D），等回答时先做下面的。
按这个顺序做，每完成一项就跑完整检查并在本地提交：
1. 「额度用尽时换账号」的开关没有接到 Ogma，接上（_ogma/settings/set 的 fallback）。
2. 命令面板里搜到的消息，选中后要跳到那一条，现在只打开会话。
3. 命令面板：中英文都能搜到，并补上更多命令。细节在 feature-gaps.md 的「命令面板」。
4. 没有账号时，主窗口直接给登录入口。
5. 真正的终端，再往后按 feature-gaps.md 第一批的顺序。

必须遵守：
- 用中文回复，写短，说白话。没验证的事直接说没验证，不编造测试结果。
- 可以在本地提交；推送前必须问我。两个仓库都改了时先推 Ogma。
- 不要打开或操作真实的 App 窗口，不要抢鼠标和焦点。用无头浏览器截图检查；
  要看真实窗口时，请我运行 scripts/demo.sh。
- 状态和逻辑写在 Go，React 只负责显示。
- 界面要统一：先找有没有现成的样式，没有充分理由不要新造一种。
  每个界面改动都要看浅色和深色两种截图。
- 命令面板、面板切换等高频操作不要加动画。不要装饰性的字母块、图标块。
- 不要动也不要提交 design/ 下未提交的 5 个 HTML；git add 只写具体文件名。
```

## 2. 现在的状态

| 仓库 | 状态 |
| --- | --- |
| `versta` | 已推送到 `6e05b0c`，CI 三项全过。之后的本地提交见 `git log origin/main..`，推送前先问用户 |
| `ogma` | 已全部推送，工作区干净 |
| `acp-go` | 已全部推送，已打 `v0.1.0` |

三个都在 `~/Projects`，只用 `main` 分支。`versta-electron` 是旧版，只作参考。更早的原生界面叫 Stratum，代码在 `git show 0f4f6ec^:app/…`。

`git status` 里有 5 个 `design/*.html` 显示为 ` A`，是用户的文件，保持原样。

### 最近做完的

- 换成 Ogma 内核，旧 Go 内核已删除（tag `legacy-go-kernel`）。
- 窗口打开变快：设置窗口从约 430 毫秒降到约 95 毫秒，主窗口从约 750 毫秒降到约 255 毫秒。是在不显示的真实 WKWebView 里量的。原因是 React 的 Suspense 占位至少停留 300 毫秒，所以懒加载一律用 `web/src/part.tsx`，**不要用 `Suspense`**。
- 骨架屏：`web/src/components/Bones.tsx`。数据可能晚到的地方都要有，超过 150 毫秒才出现，没有动画。
- 侧边栏贴到窗口边缘（macOS 27 的做法）。
- 工具栏按钮统一，见下一节。

### 没有验证的

- 工具栏统一只看过无头截图，没有在真实窗口里看。真实窗口用的是系统 Liquid Glass，无头浏览器里是近似效果。
- `feature-gaps.md` 是对照代码写的，没有把旧的两版运行起来逐项试。

## 3. 界面约定

- **工具栏按钮只有一种**：`<span className="gcap lg">` 里放 `<button>`。同一侧的放进同一个胶囊，中间用细线隔开；只有一个时自动变成圆形。侧边栏顶部、主窗口、定时任务和设置窗口都用它。原来单独的圆形样式 `.gcirc` 和设置里的 `.nav2` 已删除，不要加回来。
- 侧边栏顶部的按钮在设计稿里没有底色，这里**特意**改成和工具栏一样，因为用户要求整个界面一致。
- 弹出菜单要放在胶囊外面：玻璃里再放玻璃，模糊会失效。做法见 `SessionMenu.tsx`。
- 内容区里的小图标按钮用 `.ib`，文字按钮用 `.cbtn`，下拉用 `.popup`，分段选择用 `.seg`。
- 颜色、尺寸、动画时长只改 `tokens/tokens.json`，再跑 `go generate ./theme`。
- **动画**：高频操作不加（命令面板包括搜索时、设置页切换、会话切换）。有空间关系的可以有（侧栏收起、浮层弹出、折叠展开）。命令面板和 `/`、`@` 列表不能用系统玻璃，它们边打字边变大小，系统材质每次都会自己渐变。
- 目标设计稿是 `design/redesign-apple.html`。

**工具栏按钮的形式还没定稿**：用户看了统一后的样子，觉得仍然有点问题，要先比较几种形式再选。对比图是 [toolbar-options.png](toolbar-options.png)：A 现在的样子；B 每个按钮各自独立；C 没有底色；D 按用途分组，改动数单独一个胶囊，图标另一个。推荐 D：左右两组图标形状完全一样，数字不和图标混在一起。**用户选定之前不要自己改。**

**还没统一的**（这次只处理了工具栏，没有逐个排查）：内容区里 `.ib`、`.cbtn`、`.popup`、`.seg` 的圆角和高度各有几种变体，例如 `.popup.box`、`.seg.plain`、`.cbtn.sm`。值得整个界面过一遍，把它们归到少数几个尺寸。

## 4. 做事的规矩

- 用中文回复，写短、说白话。
- 可以在本地提交，**推送前先问用户**，每次都要重新问。Ogma 的改动提交前也要问。两个都改了时先推 Ogma，否则 Versta CI 的 `ogma-e2e` 会失败。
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

看界面：`bun run dev:web` 后在无头浏览器里打开 `?preview=N`，设置窗口加 `?window=settings`。

## 6. 前三项的入口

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
