# 长会话在自动压缩后仍失败

未修。2026-12-19 只提交了隐藏新会话里的「Ogma」标签（`21ebcc1`），与此无关。没有对着真实会话复现，也没有改压缩逻辑。

## 用户看到的

复制出来的全文类似：

```text
[unknown] This turn failed: Current turn exceeds the context budget after system instructions, tools and output reserve. Use /compact, shorten the prompt, reduce loaded tools, or choose a larger context window.
```

界面承诺用到一定比例会自动压缩较早的对话。这轮没有被压进去，直接失败。重试不会变小。`[unknown]` 不是模型名丢了。

## 失败在哪

抛错在同级仓库 `../ogma/packages/core/src/index.ts` 的 `requestContext`，约 971–973 行。Versta 只是把 Ogma 的这句话显示出来。

同一函数里还有两句，不要混：

- 约 903 行：当前这一轮自己就超了，当前工具历史不能安全压缩。
- 约 938 行：摘要跑过了，但没有把请求缩小到能装下。原文历史未改。

用户命中的是 973 行。意思是压缩分支没有提交一份更小的上下文，剩下的请求仍然 `overflow` 或 `omitted`。

## 为什么自动压缩没救下这轮

压缩会在调用模型前发生，但只折叠「上次摘要之后、本轮用户消息之前」的旧对话。系统提示、工具定义、输出预留和 5% 安全余量压不掉。

进入压缩要同时满足（约 881–896 行）：

- 有压力：`omitted > 0`，或 `originalInputTokens >= budget * 0.85`
- `throughSeq = currentUserSeq - 1` 大于上次 checkpoint 的 `throughSeq`
- 这段里还有可摘要的事件

973 行表示当时没有可再折的旧轮，或者折完仍装不下。代码不会悄悄丢掉历史。

预算在 `../ogma/packages/core/src/context.ts` 的 `fitContext`：窗口减去输出预留再减 5%。输出预留约为窗口的 35%，上限 16384。历史读取在 `../ogma/packages/storage/src/worker.mjs` 的 `contextHistory`，大约 8 MiB 封顶；被裁掉的部分记为 `omitted`。checkpoint 之后若仍有 `omitted`，而压缩条件不成立，也会走到 973 行，即使看得见的消息本身也许装得下。

手动 `/compact` 是另一条路。Versta `ogma/session_ops.go` 的 `compactSession` 调 `_ogma/session/compact`。Ogma 侧在 `packages/cli/src/acp-v2-ogma.ts`，转到 `packages/runtime/src/index.ts` 的 `compact`，再进 `packages/core/src/index.ts` 约 1048 行：停掉当前运行，把整段历史摘要成新会话。报错里说的「用 /compact」指的是这个，不是再发一次同一句。

## `[unknown]`

Versta `proto/errors.go` 的 `ClassifyError` 没认出 “context budget”，落到 `ErrUnknown`，动作是 `retry`。`view/transcript.go` 约 354 行对失败通知做分类。复制格式是 `[分类] 正文`。改分类只能去掉误导，不能让这轮成功。不要把这类错误标成可重试。

用量环上的「用到 X% 自动压缩」来自 `view/cost.go`，比例是 `CompactAt * 100 / Window`。内置 Ogma 的数字来自 `ogma/session_ops.go` 的 `_ogma/context/usage`，`compactAt` 是 `floor(budget * 0.85)`。外部引擎在 `ogma/external_ops.go` 里把 `CompactAt` 估成窗口的 75%，那不是真正的自动压缩。

## 怎么修

真修在 Ogma 的 `requestContext`，不在 Versta 输入框。

- 还有可摘要的旧轮时，先摘要再发。973 行是这条没发生。
- 系统提示、工具定义和输出预留本身已经超过窗口时，压缩历史也没用。要少带工具，或缩小输出预留。不要靠再调一次同样的自动压缩。
- 不要为了装进而静默丢历史。
- Versta 可以在收到这句时自己调用 `_ogma/session/compact`，再把同一句发到新会话。那是补救。若固定开销已经超窗，补救也会再失败。
- 分类可以另做：认出 “context budget”，不要给 retry。

Ogma 改完要重新构建 Versta 实际启动的 `ogma.mjs`。只改 Versta 源码，已安装的 `Versta.app` 和正在跑的旧进程都不会变。

## 不要动

- 输入框外观。用户已拒绝合并菜单或改行距，只要新会话不显示内置「Ogma」。
- `design/composer-concepts.html` 和 `design/.preview-*.png` 是未提交的对照稿，不是这个 bug。
