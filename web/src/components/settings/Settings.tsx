import { ArrowLeft, ArrowRight, Globe, Keyboard, Palette as PaletteIcon, Puzzle, Search, Settings2, Shield, SquareTerminal, UserRound } from "lucide-react";
import { ReplyBoundary } from "../ReplyBoundary";
import { ActionError } from "../ActionError";
import { isMyGo } from "mygo-runtime";
import { useEffect, useLayoutEffect, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { events, Versta } from "../../mygo";
import { FormBones } from "../Bones";
import { ToolButton, ToolGroup } from "@versta/ui";
import { Browser } from "./Browser";
import { Engines } from "./Engines";
import { Extensions } from "./Extensions";
import { General } from "./General";
import { Keys } from "./Keys";
import { Look } from "./Look";
import { Perms } from "./Perms";
import { matchSettingsPane, type SettingsPaneId as Pane } from "./search";
import { TerminalSettings } from "./TerminalSettings";

const panes: { id: Pane; icon: typeof UserRound; name: () => string }[][] = [
  [{ id: "engines", icon: UserRound, name: () => t.accountsAndModels() }],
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
  const error = useView(s => s.app.error);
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
  const [hist, setHist] = useState<Pane[]>(["engines"]);
  const [idx, setIdx] = useState(0);
  const pane = hist[idx] ?? "engines";
  const navigate = (next: Pane) => {
    if (next === pane) return;
    setHist((h) => [...h.slice(0, idx + 1), next]);
    setIdx(idx + 1);
  };
  const canBack = idx > 0;
  const canForward = idx < hist.length - 1;
  const [query, setQuery] = useState("");
  // Accounts and models live on the Agent page; the old pane id still opens it.
  const accounts = { id: "accounts" as Pane, icon: UserRound, name: () => t.accountsAndModels() };
  const all = [...panes.flat(), accounts];
  const shown = all.filter((p) => matchSettingsPane(p.id, p.name(), query));
  useLayoutEffect(() => {
    const requested = all.find((p) => p.id === set?.pane);
    if (requested) {
      setQuery("");
      navigate(requested.id);
    }
  }, [set?.navigation]);
  const current = all.find((p) => p.id === (pane === "accounts" ? "engines" : pane))!;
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
                <button key={p.id} className={`row ${p.id === pane || (p.id === "engines" && pane === "accounts") ? "on" : ""}`} onClick={() => navigate(p.id)}>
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
            {set.updateNote ? t.clauseSeparator() + set.updateNote : ""}
          </div>
        )}
      </aside>
      <section className="main">
        <div className="page">
          {set ? (
            <ReplyBoundary key={pane}><div className="pcol">
              {(pane === "engines" || pane === "accounts") && <Engines s={set} />}
              {pane === "general" && <General s={set} />}
              {pane === "look" && <Look s={set} />}
              {pane === "terminal" && <TerminalSettings s={set} />}
              {pane === "keys" && <Keys s={set} />}
              {pane === "perms" && <Perms s={set} />}
              {pane === "browser" && <Browser s={set} />}
              {pane === "ext" && <Extensions s={set} />}
            </div></ReplyBoundary>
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
          <ActionError message={error} />
          <div className="tt">
            <b>{current.name()}</b>
          </div>
        </div>
      </section>
    </div>
  );
}
