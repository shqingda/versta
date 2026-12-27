# 让 Ogma 正确调用第三方模型

## Context

对照 alma 源码后发现，Ogma 调用模型的方式有几处等于主动把模型调笨：「自动」会关掉思考，输出上限写死 16384，回答被截断也当成完成。目标是把这几处改对，再用真实模型对比新旧两版。

你已经定下的：
- 「自动」改成 `medium`。本来就关不掉思考的模型，继续用服务商自己的默认。
- 在会话里改强度只影响当前会话。

**更正上次的一个说法。** 我说 OpenAI 和 Codex 的新会话会停在 `low`，不准确。会话里改强度，改的是所有 Ogma 新会话共用的那个默认值（你现在是 `medium`）。记在 OpenAI 名下的 `low` 只在切换到该账号时生效，记在 Codex 名下的 `low` 根本没有地方读它。

## 16384 能不写吗

能。改成默认不发，只有下面几种例外：

| 接口 | 做法 | 依据 |
|---|---|---|
| Anthropic Messages（含走这个接口的网关） | 必填，发模型自己的上限，再按剩余上下文收紧 | 接口规定 |
| Fireworks | 发模型自己的上限 | 不发时默认只有 [2K](https://docs.fireworks.ai/faq-new/models-inference/what-are-the-maximum-completion-token-limits-for-models-and-can-they-be-increase) |
| NVIDIA | 发模型自己的上限 | 它的 GLM-5.3 页写着默认 [1024](https://docs.api.nvidia.com/nim/reference/z-ai-glm-5-3-infer) |
| Hugging Face | 发模型自己的上限 | 会转到别家，默认值不确定 |
| DeepSeek | 发模型自己的上限 | 不发时，关思考只有 8K，开思考 [64K](https://api-docs.deepseek.com/api/create-chat-completion) |
| 自定义端点 | 只有用户填了 `maxOutputTokens` 才发 | 用户自己的设置 |
| 其余全部 | **不发** | 已查到：Kimi K3 默认 [131072](https://platform.kimi.ai/docs/guide/troubleshooting)，GLM-5 默认 [65536](https://docs.z.ai/guides/overview/concept-param.md)，qwen4-max 默认就是[上限](https://help.aliyun.com/en/model-studio/qwen4-max)。alma 也不发 |

Groq、Cerebras、Together、Mistral、Copilot 等没有查到官方默认值。按不发处理，真被截断时由第 3 步接着写。

## 怎么改

第 1 到 5 步在 `../ogma`，第 6 步在 Versta。每步先写会失败的测试，再改。

### 1. 「自动」不再关掉思考
- `packages/provider/src/transport/shared.ts` 加 `autoThinkingLevel(model)`：如果不带强度的请求会关掉思考，就返回 `clampThinkingLevel(model, "medium")`；本来就不发字段的，返回 `undefined`，保持不发。
- `packages/provider/src/index.ts`：现在「没设」和「关闭」都变成 `undefined`，要分开。没设走 `autoThinkingLevel`，明确选 `off` 仍然关闭。内置服务商、自定义端点和加速档三条路都用同一个结果。
- `openai-chat.ts`（zai、qwen、together 格式）和 `google-generative-ai.ts`：关不掉思考的模型（如 GLM-5.3、Gemini 3）不再收到 `disabled` 或最低档，直接不发。同文件的 deepseek、openrouter 分支已经这样写，照着来。

### 2. 输出上限
- `packages/provider/src/index.ts`：删掉 16384，按上表决定发不发。例外名单写成 `providers.ts` 里 `BuiltinProvider` 的一个字段。
- `providers.ts`、`endpoint.ts` 和各 transport 的 `maxTokens` 改成可以不传。Anthropic 继续用现成的 `clampMaxTokensToContext`。
- 上下文预留和发出的上限分开算：预留取「模型上限、32000、窗口的 35%」里最小的。`core/src/context.ts` 的默认值一起改。gpt-6.3-astra 的压缩点从约 20.6 万变成 19.2 万，影响不大。

### 3. 被截断就接着写，光说不做就催
- `packages/core/src/index.ts` 主循环记下 `event.truncated`。没有工具调用又被截断时，加一条 `source: "reminder"` 的消息，让它从断开处继续，不要重复。
- 连续最多 5 次，调用过工具就重新计数。5 次后仍被截断，这一轮按**失败**结束并写明原因，不再显示完成。
- `packages/core/src/early-end.ts`：最后一句只说要做什么（「我来看一下」「let me check」，或以冒号结尾）就提醒它动手，连续最多 2 次。提问、「如果需要我可以」、「我先到这」不算。规则参考 alma 的 `announcedNextStep`（MIT，注明来源）。
- 清单没走完和空回复的提醒不变，仍是一轮一次。

### 4. 子 agent 和备用模型沿用强度
- `packages/runtime/src/models.ts` 的 `namedModel` 现在把设置清空。改为带上强度，按目标模型的 `capabilities` 贴到支持的档位，不支持也不报错。
- 指定了模型的子 agent（`delegation.ts`）和备用模型（`index.ts`）用主会话的强度。
- `lightModel`（标题、摘要）固定用 `low`，免得第 1 步让它们变慢变贵。

### 5. 几处小修
- **新模型识别**（`provider/src/discovery.ts`）：先按模型名在整张 `models.json` 里找同名的，取思考、图片、上下文和上限；找不到再用正则，版本号不再写死，`claude-sonnet-5`、`grok-5`、`gpt-7` 都能认出来。
- **读文件**（`tools/src/index.ts`）：默认 2000 行，最多 2000 行，总量约 48000 字符。超出时在整行处停下，并写明下一次的 `offset`。
- **技能说明**：支持 `|`、`>` 多行写法和引号。
- **工具参数**（`core/src/tool-registry.ts`）：`z.toJSONSchema(t.schema, { io: "input" })`，有默认值的参数不再标成必填。

### 6. Versta
- `view/service_composer.go`：`SetEffort` 只更新当前会话，不写设置。
- `SwitchAccount` 不再改默认强度。切走再切回时要恢复的强度，按「会话 + 账号」记在 `Store` 内存里。
- 删掉 `proto/settings.go` 的 `AccountEfforts`，已经记住的两个 `low` 会在下次保存设置时消失。改 `view/composer_test.go` 里对应的用例。
- `CHANGELOG.md` 的「未发布」加几条，包括「自动」会更慢、更费额度。
- 本计划存为 `docs/ogma-model-calls.md`，做完后补上改前改后的结果。

**注意**：Versta 工作区现在有另一批没提交的界面改动（17 个文件，含 `CHANGELOG.md`），今天 11:58 还在变。我不碰那些内容，提交时也只提交自己的行。

## 验证

**离线，用假模型**
- 扫一遍 `models.json` 里全部推理模型，用「自动」生成请求：没有一个带关闭思考的字段，没有一个带 16384；例外名单里的带模型自己的上限；明确选 `off` 的仍然关闭。
- 四种接口各测一次「只有思考就被截断」后的下一次请求，确认历史格式合法。
- 主循环：截断一次后接着写完；连续截断按失败结束；「我来看一下」会被催；提问和正常收尾不会被催。
- 子 agent、备用模型的强度；同名模型识别；读文件的边界；技能说明的三种写法。
- 会随之改动的旧断言：`context-usage`、`session-settings`、`api-key-providers-parity`、`openai-chat-parity`、`google-parity`、`provider-live-catalog`。
- Versta 的 `ogma/longwork_e2e_test.go` 加 `TestCutOffReplyGoesOn`，`testdata/fixture.mjs` 加「回答被截断」。

**全部检查**
- Ogma：`pnpm check`
- Versta：`bun run typecheck && bun run test && bun run build:web`
- Versta：`go vet ./... && VERSTA_E2E_OGMA=$HOME/Projects/ogma/dist/ogma.mjs go test ./...`，再用 `-v` 确认新用例没有 `SKIP`

**真实模型（要你另外同意花额度）**
- 用 `ogma/scripts/bench-live.mjs` 对比新旧两版，先跑少量，报告用量。
- 第 1 步要用 `grok-4.3` 测：`grok-4.7` 本来就关不掉思考，看不出差别。第 2 到 5 步用 `grok-4.7`。
- 没有稳定好处的改动退掉。

## 不在这次做
- 系统提示词加「按任务原话的标准验收」。等真实对比有了基线再试，否则分不清是谁的功劳。
- 照搬 alma 的其他功能。

## 需要你点头的节点
提交 Ogma、推送、更新 `scripts/ogma.ref`、发版、跑真实模型，都会先问你。两边都推时先推 Ogma。

## 做完后的结果

2026-12-27，Ogma 的改动在 `6b70b0d`。

| | 改前 | 改后 |
|---|---|---|
| 「自动」强度 | 很多模型收到关闭思考的字段 | `medium`；关不掉思考的模型不发，由服务商决定 |
| 输出上限 | 一律不超过 16384 | 默认不发；例外的几种发模型自己的上限 |
| 回答被截断 | 当成完成 | 接着写，连续超过 5 次按失败结束 |
| 只说不做 | 当成完成 | 提醒动手，连续最多 2 次 |
| 子 agent、备用模型的强度 | 丢掉 | 沿用会话的，按目标模型贴到最近的一档 |
| 会话里改强度 | 改掉所有新会话的默认值 | 只改这个会话 |

计划之外多做的：

- 只有思考就被截断的回答，不再放进下一次请求，免得接口拒收不完整的思考记录。
- 只在列表里出现的 Claude 模型，按 Anthropic 表里的方式要求思考；表里没有的新型号按强度，不按 token 数。
- 技能说明最多取 1024 个字符，免得把小窗口占满。

检查：Ogma 1338 个测试和 26 个脚本测试通过；Versta 的页面检查和 Go 测试通过，新加的 `TestCutOffReplyGoesOn` 和 `TestEffortStaysInSession` 都真的跑了。

### 真实模型对比

2026-12-27，只用 Grok，「自动」强度，新旧两版同时跑。任务带隐藏用例。

| 模型 | 任务 | 旧版 | 新版 |
|---|---|---|---|
| grok-4.3 | 按规则写工时计算 | 1/3 | 3/3 |
| grok-4.3 | 修并发缓存的 bug | 0/3 | 1/3 |
| grok-4.7 | 按规则写工时计算 | 2/2 | 2/2 |
| grok-4.7 | 修并发缓存的 bug | 0/1 | 1/1 |
| grok-4.7 | 999 行的长回答 | 1/1 | 1/1 |

- grok-4.3 合计从 1/6 到 4/6，总耗时 918 秒对 1025 秒，标价 $0.79 对 $0.61。方向是好的，次数太少，不算定论。
- grok-4.7 本来就关不掉思考，看不出稳定差别。它的工时和缓存任务每次都用满 10 分钟被停掉，成绩按停下时的文件算；另有一组跑到 4 分钟时手动停掉，没有算进来。
- 评分改过两次：第一轮 12 次因为评分不公平作废；第二轮有一条用例违反任务说明，改正后用留下的文件重新评分，改正前 grok-4.3 两版都是 1/6。
- 长回答的正文只有约 1.3 万 token，没有碰到 16384，所以没有测到上限的影响。
- 按标价约 $5.82，其中作废的一轮 $1.39。

**没有验证的**：截断后接着写、光说不做的提醒，只在假模型上验证过；子 agent 和备用模型的强度也是。Grok 以外的服务商都没有真实跑过。Groq、Cerebras、Together、Mistral、Copilot 不发上限时的默认值没查到。
