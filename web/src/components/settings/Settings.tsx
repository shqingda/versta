import { ArrowLeft, ArrowRight, Cable, Globe, Keyboard, Palette as PaletteIcon, Puzzle, Search, Settings2, Shield, SquareTerminal, UserRound } from "lucide-react";
import { isMyGo } from "mygo-runtime";
import { useEffect, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { events, Versta } from "../../mygo";
import { FormBones } from "../Bones";
import { ToolButton, ToolGroup } from "@versta/ui";
import { Accounts } from "./Accounts";
import { Browser } from "./Browser";
import { Engines } from "./Engines";
import { Extensions } from "./Extensions";
import { General } from "./General";
import { Keys } from "./Keys";
import { Look } from "./Look";
import { Perms } from "./Perms";
import { TerminalSettings } from "./TerminalSettings";

type Pane = "engines" | "accounts" | "general" | "look" | "terminal" | "keys" | "perms" | "browser" | "ext";

const panes: { id: Pane; icon: typeof UserRound; name: () => string }[][] = [
  [{ id: "accounts", icon: UserRound, name: () => t.accountsAndModels() }, { id: "engines", icon: Cable, name: () => t.engineSettings() }],
  [
    { id: "general", icon: Settings2, name: () => t.general() },
    { id: "look", icon: PaletteIcon, name: () => t.appearance() },
    { id: "terminal", icon: SquareTerminal, name: () => t.terminal() },
    { id: "keys", icon: Keyboard, name: () => t.shortcutsPane() },
  ],
  [
    { id: "perms", icon: Shield, name: () => t.permissionsPane() },
    { id: "browser", icon: Globe, name: () => t.settingsBrowser() },
    { id: "ext", icon: Puzzle, name: () => t.extensions() },
  ],
];

/**
 * 设置窗口的外壳：侧栏、搜索、前进后退。每个面板各自一个文件。
 * 设置的内容和说明文字由 Go 给出，这里只记住看到了哪一页。
 */
export function Settings() {
  const set = useView((s) => s.settings);
  useEffect(() => !isMyGo() ? undefined : events.menuAction.on(key => {
    if (key === "close") {
      const el = document.activeElement ?? document.body;
      if (document.querySelector(".sheet:not([hidden]), .pop:not([hidden])")) {
        el.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
      } else act(Versta.closeWindow());
    } else if (key === "find") document.querySelector<HTMLInputElement>(".search input")?.focus();
    else if (["larger", "smaller", "reset"].includes(key)) act(Versta.shortcut(key));
  }), []);
  const [hist, setHist] = useState<Pane[]>(["accounts"]);
  const [idx, setIdx] = useState(0);
  const pane = hist[idx] ?? "accounts";
  const navigate = (next: Pane) => {
    if (next === pane) return;
    setHist((h) => [...h.slice(0, idx + 1), next]);
    setIdx((i) => i + 1);
  };
  const canBack = idx > 0;
  const canForward = idx < hist.length - 1;
  const [query, setQuery] = useState("");
  const all = panes.flat();
  const paneKeywords: Record<Pane, string> = {
    accounts: "账号 模型 默认 推理 额度 切换 收藏 account model quota fallback",
    engines: "接入 引擎 codex acp cli 外部 engine provider",
    general: "通用 回车 并发 详略 通知 防休眠 建议 排队 插话 general return concurrent detail notify sleep",
    look: "外观 主题 浅色 深色 字体 字号 动画 透明 语言 appearance theme font language",
    terminal: "终端 字体 滚动 光标 主题 terminal scrollback cursor",
    keys: "快捷键 按键 shortcut keybinding",
    perms: "权限 审批 规则 permission approval rules",
    browser: "浏览器 下载 缓存 历史 清理 browser downloads history clear",
    ext: "扩展 mcp 技能 钩子 插件 extensions skills hooks plugins",
  };
  const q = query.trim().toLowerCase();
  const shown = q
    ? all.filter((p) => p.name().toLowerCase().includes(q) || paneKeywords[p.id].toLowerCase().includes(q))
    : all;
  useEffect(() => {
    const requested = all.find((p) => p.id === set?.pane);
    if (requested) {
      setQuery("");
      navigate(requested.id);
    }
  }, [set?.navigation]);
  const current = all.find((p) => p.id === pane)!;
  return (
    <div className="win swin">
      <aside className="sb lg">
        <div className="sb-top" />
        <label className="row search">
          <Search />
          <input placeholder={t.searchSettings()} value={query} onChange={(e) => setQuery(e.target.value)} />
        </label>
        {panes.map((g, i) => (
          <div key={i}>
            {i > 0 && <div className="sgap" />}
            {g
              .filter((p) => shown.includes(p))
              .map((p) => (
                <button key={p.id} className={`row ${p.id === pane ? "on" : ""}`} onClick={() => navigate(p.id)}>
                  <p.icon />
                  {p.name()}
                </button>
              ))}
          </div>
        ))}
        <span className="grow" />
        {set?.version && (
          <div style={{ fontSize: 11, color: "var(--label2)", padding: "0 8px 14px" }}>
            Versta {set.version}
            {set.updateNote ? ` · ${set.updateNote}` : ""}
          </div>
        )}
      </aside>
      <section className="main">
        <div className="page">
          {set ? (
            <div className="pcol" key={pane}>
              {pane === "engines" && <Engines s={set} />}
              {pane === "accounts" && <Accounts s={set} />}
              {pane === "general" && <General s={set} />}
              {pane === "look" && <Look s={set} />}
              {pane === "terminal" && <TerminalSettings s={set} />}
              {pane === "keys" && <Keys s={set} />}
              {pane === "perms" && <Perms s={set} />}
              {pane === "browser" && <Browser s={set} />}
              {pane === "ext" && <Extensions s={set} />}
            </div>
          ) : (
            <div className="pcol">
              <FormBones />
              <div className="gh" />
              <FormBones rows={2} />
            </div>
          )}
        </div>
        <div className="edge" />
        <div className="tb">
          <ToolGroup>
            <ToolButton title={t.back()} aria-label={t.back()} disabled={!canBack} onClick={() => canBack && setIdx((i) => i - 1)}>
              <ArrowLeft />
            </ToolButton>
            <ToolButton title={t.forward()} aria-label={t.forward()} disabled={!canForward} onClick={() => canForward && setIdx((i) => i + 1)}>
              <ArrowRight />
            </ToolButton>
          </ToolGroup>
          <div className="tt">
            <b>{current.name()}</b>
          </div>
        </div>
      </section>
    </div>
  );
}
