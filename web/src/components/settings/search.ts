export type SettingsPaneId = "engines" | "accounts" | "general" | "look" | "terminal" | "keys" | "perms" | "browser" | "ext";

export const SETTINGS_PANE_KEYWORDS: Record<SettingsPaneId, string> = {
  accounts: "账号 模型 默认 推理 额度 切换 收藏 account model quota fallback",
  engines: "接入 引擎 codex acp cli 外部 engine provider",
  general: "通用 语言 对话 运行 后台 常驻 退出后继续运行 闲置 回车 并发 详略 通知 防休眠 建议 排队 插话 general language background daemon return concurrent detail notify sleep",
  look: "外观 主题 浅色 深色 字体 字号 动画 透明 appearance theme font",
  terminal: "终端 字体 滚动 光标 主题 terminal scrollback cursor",
  keys: "快捷键 按键 shortcut keybinding",
  perms: "权限 审批 规则 permission approval rules",
  browser: "浏览器 下载 缓存 历史 清理 browser downloads history clear",
  ext: "扩展 mcp 技能 钩子 插件 extensions skills hooks plugins",
};

export function matchSettingsPane(id: SettingsPaneId, name: string, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (!q) return true;
  if (id === "engines" && SETTINGS_PANE_KEYWORDS.accounts.includes(q)) return true;
  return name.toLowerCase().includes(q) || SETTINGS_PANE_KEYWORDS[id].toLowerCase().includes(q);
}
