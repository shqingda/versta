# Versta 前端重构计划

**目标是保持现有功能、交互和性能，降低后续开发的复杂度与 Bug 风险。**

本轮已执行 R0–R11。详见[分阶段验收、性能对照与回退步骤](frontend-refactor-results.md)。勾选项代表已有实现和对应验证。数小时的内存长测按要求暂缓，尚未与 main 整合。

## 一、整体进度

| 阶段 | 任务 | 状态 |
| --- | --- | --- |
| R0 | 回归测试与性能基准 | 🟡 基线、两分钟压力与短时释放检查通过，长测暂缓 |
| R1 | 错误处理与恢复体验 | ✅ 已接入统一错误处理和局部恢复 |
| R2 | Store 同步可靠性 | ✅ 已通过回放和故障测试 |
| R3 | 全局事件与组件通信 | ✅ 会话隔离与单次回填通过 |
| R4 | Composer 输入框重构 | ✅ 已拆分，合成输入及选图回归通过 |
| R5 | Changes 变更面板重构 | ✅ 版本隔离与超时重试通过 |
| R6 | Transcript 消息流重构 | ✅ 动态高度、跳转与回填通过 |
| R7 | App 窗口与布局重构 | ✅ 窗口开关与后台重开通过 |
| R8 | Sidebar 与会话管理 | ✅ 隔离会话操作与渲染计数通过 |
| R9 | 浮层与公共组件统一 | ✅ 缩放、嵌套弹窗与键盘通过 |
| R10 | 性能专项优化 | ✅ 三轮桌面对照与内存趋势已记录 |
| R11 | 全量回归与整合 | 🟡 自动化、微信拼音与原生窗口通过，长测暂缓，待整合 |

---

## 二、具体执行内容

### R0 — 完善回归测试与性能基准

**优先级 P0**

已有[基础测试与性能记录](error-recovery.md)，还需要补全。

- [x] Go 全量测试
- [x] TypeScript 单元测试
- [x] [离线桌面端交互测试框架](../scripts/desktop-errors.mjs)
- [x] [万条消息性能基准](../web/src/performance.test.ts)
- [x] 流式 Patch 性能基准
- [x] 清理单元、组件和 E2E 测试。移除已失效或没有验证有效行为的用例，合并重复覆盖同一风险的用例。保留各层独有的验证和历史 Bug 回归场景。
- [x] 会话快速切换测试
- [x] 草稿、附件及输入法回归测试
- [x] 自动滚动、搜索定位回归测试
- [x] Git Diff 各种状态回归测试
- [x] 原生窗口生命周期测试
- [x] CPU、内存和启动耗时基准
- [x] 短时面板释放检查
- [ ] 长时间运行及内存泄漏测试（按要求暂缓）

后续每个重构阶段都要通过对应的回归测试。

### R1 — 错误处理与恢复体验

**优先级 P0**

#### 第一轮已完成

- [x] 发送失败恢复文字
- [x] 防止覆盖新草稿
- [x] 错误详情展示
- [x] 回退重试确认
- [x] 消息组件错误隔离
- [x] 懒加载失败恢复
- [x] Diff 加载失败重试

#### 第二轮计划

- [x] 统一错误的数据结构与展示策略
- [x] 区分业务失败、连接失败、权限失败、未知执行结果
- [x] 优化 API 错误和模型错误的可读性
- [x] 消除重复错误提示
- [x] 补充 Bridge 通信异常反馈
- [x] 改善设置保存失败体验
- [x] 完善局部 Error Boundary
- [x] 敏感信息脱敏

保留已有错误分类与恢复机制，逐项完善。结果未知时不自动重发，不自动回退文件。

### R2 — Store 同步可靠性

**优先级 P0**

第一项优先开展的结构性重构。

#### 当前结构

```text
store.ts
├── 数据结构
├── Patch 计算
├── Snapshot
├── 订阅
├── 重同步
└── 开发预览
```

#### 计划结构

```text
state/
├── store.ts
├── patch.ts
├── snapshot.ts
├── sync.ts
└── selectors.ts
```

#### 具体工作

- [x] 合并重复的 Snapshot 请求
- [x] 防止旧快照覆盖新状态
- [x] 重同步期间缓存增量 Patch
- [x] 处理 Patch 缺失、重复和乱序
- [x] 重同步失败恢复
- [x] 保持对象引用稳定性
- [x] 保留 `structureRev` 优化
- [x] 检查大消息集合复制成本

**保留自研 Store，不引入 Zustand 或 TanStack Query。**

先通过测试复现风险，再修改对应实现。验收时确认版本不倒退、最终状态与 Go 快照一致，流式文本追加不重建消息树。

### R3 — 全局事件与组件通信

**优先级 P1**

当前部分通信依赖全局 DOM 事件。

```ts
window.dispatchEvent(...)
window.addEventListener(...)
```

计划建立明确的业务操作接口。

```ts
composer.appendText()
composer.appendSelection()
composer.attachFiles()
composer.focus()

inspector.openFile()
inspector.showDiff()
```

- [x] 盘点所有全局事件和监听器
- [x] 移除不必要的跨组件 DOM 事件
- [x] 使用类型安全的操作接口
- [x] 使用 React Context 管理局部作用域
- [x] 为操作绑定对应会话
- [x] 检查事件监听器清理
- [x] 避免组件卸载后的异步回调

保留系统快捷键、原生窗口及 MyGo 等真正需要的全局事件。优先验证 LoomKit 回填和附件选择，确保点击一次只执行一次。

### R4 — Composer 输入框重构

**优先级 P1，风险较高**

这是最需要小心的模块。

#### 计划结构

```text
dock/
├── Composer.tsx
├── ComposerInput.tsx
├── ComposerHighlights.tsx
├── ComposerAttachments.tsx
├── ComposerToolbar.tsx
├── SendFailure.tsx
├── useDraft.ts
├── useComposerSubmit.ts
├── useComposerKeyboard.ts
├── useAttachments.ts
└── completions.ts
```

#### 实施顺序

- [x] 提取纯文本高亮逻辑
- [x] 提取附件读取逻辑
- [x] 防止异步附件串会话
- [x] 提取发送与 Steer 操作
- [x] 独立草稿恢复逻辑
- [x] 提取快捷键处理
- [x] 提取输入框尺寸测量逻辑
- [x] 减少无关状态引起的重新渲染

#### 重点保护

- 中文输入法
- Enter / Shift+Enter / ⌘Enter
- 多行输入
- Slash Commands
- 文件引用
- 草稿保存
- 历史消息
- 排队和 Steer
- 中断任务
- LoomKit 回填

**不会一次性重写 Composer。** 每步验证焦点、选区和输入延迟。覆盖 400 ms 草稿保存间隔内切换会话、异步读图时切换会话和发送失败后继续编辑。

### R5 — Changes 变更面板重构

**优先级 P1**

当前 `Changes.tsx` 承担了过多业务逻辑。

#### 计划拆分

```text
inspector/
├── Changes.tsx
├── ChangesToolbar.tsx
├── ChangesFileList.tsx
├── ChangesReview.tsx
├── RevisionActions.tsx
├── PullRequestActions.tsx
├── ChangedFile.tsx
├── ReviewDiff.tsx
├── useChangesNavigation.ts
└── useChangesFilter.ts
```

- [x] 分离 Git 操作与界面展示
- [x] 分离 PR 操作
- [x] 分离过滤、展开、定位状态
- [x] 简化菜单状态
- [x] 保留分批挂载与懒加载
- [x] 检查 Diff 缓存失效
- [x] 检查旧版本数据残留
- [x] 优化大图片、大文件内存占用
- [x] 保留 HTML、图片、SVG 预览

不会改变 Git 提交、撤销和文件恢复语义。验证修改、新增、删除、损坏和超时重试，切换范围后仍能定位正确文件。

### R6 — Transcript 消息流重构

**优先级 P1，性能敏感**

#### 计划结构

```text
transcript/
├── Transcript.tsx
├── MessageTree.ts
├── MessageList.tsx
├── UserMessage.tsx
├── AgentMessage.tsx
├── Thought.tsx
├── ToolEntry.tsx
├── NoticeEntry.tsx
├── TurnActions.tsx
├── useAutoScroll.ts
├── useVirtualWindow.ts
├── useMessageMeasure.ts
└── jump.ts
```

#### 具体工作

- [x] 拆分 `Entries.tsx` 中的不同消息类型
- [x] 分离消息树构建
- [x] 分离自动贴底逻辑
- [x] 分离搜索与跳转
- [x] 分离高度测量
- [x] 检查动态内容高度缓存
- [x] 避免流式更新导致无关消息重绘
- [x] 保持 LoomKit 组件交互状态
- [x] 检查 Markdown 重复解析成本

**继续保留现有虚拟列表。** 只有基准证明当前实现存在显著瓶颈，备选方案又能通过全部行为回归时，才考虑替换。

> 原文在 R6 最后一句截断。该句后半及以下 R7–R11 的执行细节按进度表和既有约束续拟。

验证 80 到 81 条消息的虚拟化切换、万条历史消息、图片动态增高、主动上翻、搜索定位和贴底。交互组件滚出再进入时，状态按会话、消息和组件隔离。

### R7 — App 窗口与布局重构

**建议优先级 P2，涉及原生窗口生命周期**

#### 计划结构

```text
app/
├── WindowLayout.tsx
├── WindowTools.tsx
├── SessionToolbar.tsx
├── PanelDivider.tsx
├── GlobalOverlays.tsx
├── usePanelWidth.ts
├── useWindowLayout.ts
└── useWindowShortcuts.ts
```

- [x] 保留 App.tsx 入口，先提取面板尺寸和拖拽逻辑
- [x] 分离窄窗口布局判断和窗口尺寸监听
- [x] 分离原生菜单、快捷键分发和清理逻辑
- [x] 提取会话工具栏与全局浮层，保持懒加载时机
- [x] 验证主窗口、设置窗口、后台运行及关闭再打开

重点验证连续拖拽后宽度不回跳、快捷键只触发一次、关闭浮层后焦点回到原控件。

### R8 — Sidebar 与会话管理

**建议优先级 P2**

#### 计划结构

```text
sidebar/
├── Sidebar.tsx
├── SessionList.tsx
├── SessionRow.tsx
├── SessionMenu.tsx
├── ProjectFilter.tsx
├── AccountFooter.tsx
└── useShownSessions.ts
```

- [x] 先提取项目过滤和账号区域，再分离列表与会话行
- [x] 保留列表排序、分组、增量显示及未读状态
- [x] 将右键菜单操作绑定到打开菜单时的会话或项目
- [x] 验证快速切换、重命名、归档、撤销和删除确认
- [x] 测量消息流式追加时无关会话行的渲染次数

会话切换不丢草稿，列表位置不跳动。删除与归档测试只使用隔离数据。

### R9 — 浮层与公共组件统一

**建议优先级 P2**

沿用 `packages/ui` 的 Layers、Sheet、Controls、TabTrack 和设计令牌。

- [x] 盘点菜单、右键菜单、Popover 和 Sheet 的重复定位与关闭逻辑
- [x] 先统一焦点恢复、Esc、Tab 和点击外部关闭，再逐个迁移调用点
- [x] 复用已有样式、动画和减少动态效果设置
- [x] 验证窗口边缘、不同缩放比例、多层弹窗及键盘导航
- [x] 检查浮层关闭后是否仍存在监听器或尺寸观察器

保留现有视觉和操作习惯。只有反复复现的定位问题证明有必要时，才评估 Floating UI。

### R10 — 性能专项优化

**建议优先级 P1，测量贯穿 R0–R9**

- [x] 用相同设备、构建模式、窗口尺寸和数据重跑 R0 基准
- [x] 分别测量 Go 序列化、Bridge 传输、Patch 应用、React 提交与布局
- [x] 检查超长会话、流式 Markdown、LoomKit 和大图片 Diff 的重复工作
- [x] 记录冷启动、输入延迟、滚动帧时间、空闲 CPU、峰值内存和长时内存趋势
- [x] 每次只优化一个已确认瓶颈，保留前后对照与回退方式

前后各测三轮，记录 P50、P95、P99 和构建体积。微基准与桌面实测分别报告。没有可重复收益的复杂优化不保留。

### R11 — 全量回归与整合

**建议优先级 P0，整合前必须完成**

- [x] 对照测试删减清单，确认关键行为、历史 Bug 和性能基准仍有覆盖，记录删除或合并理由。
- [x] 复跑 Go 全量测试、Vitest、TypeScript 类型检查、生产构建和离线桌面交互
- [x] 重新生成 MyGo 绑定，检查 Go 接口、TypeScript 和本地化资源一致性
- [x] 在干净检出环境验证 [LoomKit 接入](inline-ui.md)，由 CI 安装固定提交的公开仓库
- [x] 对照原工作区 0.1.5 的最终变更，列出冲突和整合顺序
- [x] 在隔离环境复验历史 Bug、原生输入法和窗口生命周期
- [ ] 长时间运行（按要求暂缓）
- [x] 输出分阶段变更、性能对照、未测场景、剩余风险与回退步骤

## 三、每阶段实施与回退原则

1. 先固定现有行为，再提取职责。结构调整、行为修复和性能优化分别验证。
2. 每次只改一条路径。出现历史 Bug、数据丢失或可重复的性能下降时，暂停该阶段并定位，只撤回本阶段自己的改动。
3. 只在 Versta 的 `codex/context-ui` 工作树实施。保留现有未提交内容，不动原 main、0.1.5 工作及原目录 design。未经另行授权不合并、推送或发布。
4. 默认不新增依赖，不引入格式化或严格规范工具。第三方库需要显著收益证据，下载或安装前先说明。
5. 优先使用离线桌面验收。确需真实账号时，使用可用的最低成本模型与最低推理强度，限制输出长度。
6. 每次改动先检查已有测试，优先复用或补充现有用例。只有存在未覆盖的具体风险时才新增测试，选择能可靠复现问题的最小层级。避免重复断言、只检查实现细节或为凑覆盖率添加用例。
