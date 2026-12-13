# @versta/ui

Versta 的私有 Bun 工作区包。根目录运行 `bun run dev:ui`，访问 [组件预览](http://localhost:5174/)。预览只用示例数据，不启动 MyGo、Ogma，也不读账号。桌面应用仍用 `bun run dev:web`。

## 从哪里读

- [UI](src/UI.tsx) 和 [Controls](src/Controls.tsx) 提供按钮、输入框、开关、原生选择器和分段选择。组件接收值、文案和回调。业务状态由 Go 管理。
- [Tools](src/Tools.tsx) 的 GlassTabs 移动选中背景。[TabTrack](src/TabTrack.tsx) 在退出动画结束前保留关闭的标签，避免相邻标签跳动。
- [Sheet](src/Sheet.tsx) 是唯一的弹窗，底层用 Base UI Dialog 圈定焦点、处理 Esc 和隔离背景。调用方只传 `onDismiss`，遮罩已包含在内。焦点归还由我们自己做，因为 Base UI 等退出动画结束才归还，会抢走用户刚移开的焦点。
- [Layers](src/Layers.tsx) 管理菜单的焦点和键盘循环，调用方决定 Esc 和点外关闭行为。[motion](src/motion.ts) 通过真实节点等待动画结束。快速重开时，旧动画的回调不能卸载新浮层。

新代码从 `@versta/ui` 导入。桌面旧入口暂时转导出，保持现有调用方不变。独立预览使用 [styles/index.css](styles/index.css)。桌面端的 [样式入口](../../web/src/styles/index.css) 按原有顺序穿插业务样式，系统玻璃覆盖放在最后。修改设计变量时编辑 [tokens.json](../../tokens/tokens.json)，在仓库根目录运行 `go generate ./theme`。

## R3 验收要点

1. 在会话工具栏打开菜单，首项获得焦点。检查上下键、Home、End、Tab 双向循环、Esc、点外关闭和快速重开。
2. 从菜单打开删除确认框，初始焦点在取消。用 Tab 和 Shift+Tab 切换，按 Esc 退出。不要执行删除。
3. 在浅深色及减弱动态下对比标签和浮层，检查切换时的焦点与退出时机。命令面板和搜索保持无动画。
4. 运行 `bun run typecheck` 和 `bun run test`，确认新包和原应用的用例都被收集。

弹窗已改用 Base UI 1.9，菜单仍是自研。调用方只认 `@versta/ui` 的接口，底层可以逐个替换。
