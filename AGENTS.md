# Versta

macOS 桌面编码 agent：Go 后端，MyGo 窗口里跑 React 页面。默认内核是同级目录 `../ogma`，通过 ACP v2 连接，另可接 Codex、Grok Build、Claude Code、Pi、OpenCode。

- 目录和发布步骤：[README.md](README.md)
- 界面约定、按钮尺寸、容易踩的坑：[docs/handoff.md](docs/handoff.md) 第 3、7 节，改界面或审批前先读
- 进度和没验证的事：[docs/ROADMAP.md](docs/ROADMAP.md)

## 分工

- 状态和判断写在 Go，页面只负责显示：`host/`（不涉及模型）→ `ogma/`（接各个 agent）→ `client/`（协议状态，无 I/O）→ `view/`（窗口显示什么）→ `web/`。
- 只有 `ogma/` 能引用 acp-go，`view/` 不能引用 mygo，有测试守着。ACP 新功能只做 v2。
- 生成的文件不要手改：改 `locales/*.json` 或 `view.Versta` 的方法后跑 `bun run generate`，改 `tokens/tokens.json` 后跑 `go generate ./theme`。
- Go 里的空列表传 `[]`，`null` 会被页面当成还在读取。

## 检查

改动小先跑相关的包，完成前全部跑一遍。

```bash
bun run typecheck && bun run test && bun run build:web
```

```bash
go vet ./... && VERSTA_E2E_OGMA=$HOME/Projects/ogma/dist/ogma.mjs go test ./...
```

- **漏了 `VERSTA_E2E_OGMA`，和 Ogma 对接的测试会直接跳过，看着像通过。** 只跑单个测试时也要带上，用 `-v` 确认没有 `SKIP`。
- 改了 Ogma 要先在 `../ogma` 跑 `pnpm build`，测试用的是它的 `dist/`。
- 窗口、网页面板、预览的改动再跑真实窗口用例，它在后台运行，不抢焦点：`node scripts/desktop-errors.mjs --background`，预览加 `--preview`。屏幕锁着时会失败。
- 看页面：`bun run dev:web`，打开 `http://localhost:5173/?scene=busy`，名字见 `view/scenes_test.go`；设置窗口是 `?scene=settings-general&window=settings`。浅色和深色都要看。
- 模型相关的测试用 `ogma/testdata/fixture.mjs` 的假模型。不用真实账号，除非用户同意花额度。

## 界面

- 先找现成的样式和组件，不新造一种。没让改的地方保持原样。
- 不加说明性的小字和脚注，控件靠名称和布局说清楚。
- 不用“·”连接名称，账号和套餐除外。
- 懒加载用 `web/src/part.tsx`，不用 `Suspense`。

## 规矩

- 用中文回复，写短，说白话。没验证的直接说没验证。
- 推送、发版、提交 Ogma 的改动，都要先得到用户同意。两边都改了时先推 Ogma，再改 `scripts/ogma.ref`。不主动开 PR。
- `git add` 只写具体文件名。临时文件和自己启动的进程用完清掉，不动 `$TMPDIR/versta-demo` 里用户的数据。
- 更新签名的密钥只在 GitHub 的 `MYGO_UPDATER_PRIVATE_KEY` 里，不删除、不覆盖、不重新生成。
- 用户看得见的改动写进 `CHANGELOG.md`。
