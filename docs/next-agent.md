# Versta 接手卡 · 2026-12-13

待修、与下面进度无关：长会话报 context budget，自动压缩没接住。说明在 [context-budget.md](context-budget.md)。

## 进度

- 六阶段，P0 到 P4 已推送（Versta `41d41e5`，Ogma `bc26e9e`）。P5 见 [ROADMAP](ROADMAP.md) 和 [ACCEPTANCE](ACCEPTANCE.md)，旧 handoff 的待办有些已完成。
- Versta P5 的提交都在本地，用 `git log origin/main..` 查看，完整检查已通过。
- Ogma 未提交：`packages/cli/src/acp-serve.ts` 的 `flowingInput`、`tests/acp-input.test.ts` 和 CHANGELOG。常规测试通过。

## 待办

1. 问用户后提交 Ogma，再问推送，先 Ogma 后 Versta。
2. 更新签名私钥缺失，请用户找回或决定重新生成，不要自行生成。
3. 请用户跑 `scripts/demo.sh` 看真实窗口。
4. 漏读修复没有在高负载下复测。**用户已明确不要再跑占满 CPU 的压测。** 若日常使用中再出现，试 `Bun.stdin.stream()`。

文件页是只读的（用户决定），不要把应用内编辑加回来。

已知边界：外部 CLI 只有 Codex app-server 和手动 ACP v2，计划与工作树交接仅内置 Ogma，终端恢复目录和标签不恢复进程。

## 可复制的提示词

> 继续接手 ~/Projects/versta。先看 docs/next-agent.md、docs/ROADMAP.md 和 docs/ACCEPTANCE.md，再按 docs/handoff.md 核对开发约定，检查 git status 和 gh run list --branch main -L 1。只做尚未完成的验收项，中文简短汇报，节约 5h 额度，别过度工程。Go 管状态和逻辑，React 负责展示，复用现有组件。界面改动用无头浏览器看浅深色截图。不操作真实窗口，不抢焦点，不跑占满 CPU 的压测，不用真实账号，真机请用户跑 scripts/demo.sh。保持共享目录可构建。design/ 五个 HTML 不碰，git add 逐文件。每项完整检查后在 Versta 本地提交。每次推送另问，Ogma 提交也要先问，两仓都推时先 Ogma。历史授权已用完。没验的明说，额度紧张就更新这份卡片。

## 完整检查

```sh
bun run typecheck && bun run test && bun run build:web && go vet ./... && go build -o /dev/null ./cmd/versta && VERSTA_E2E_OGMA="$HOME/Projects/ogma/dist/ogma.mjs" go test ./...
```
