import { Globe, Keyboard, Palette as PaletteIcon, Puzzle, Search, Settings2, Shield, SquareTerminal, UserRound, X } from "lucide-react";
import { ReplyBoundary } from "../ReplyBoundary";
import { ActionError } from "../ActionError";
import { useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { FormBones } from "../Bones";
import { IconButton, Sheet } from "@versta/ui";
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
 * 设置，盖在窗口上的一层：左边是搜索和目录，右边是选中的一页，每页各自一个文件。
 * 设置的内容和说明文字由 Go 给出，这里只记住看到了哪一页。
 */
export function Settings() {
  const error = useView(s => s.app.error);
  const now = useView((s) => s.settings);
  // 关闭时 Go 已经不给内容了，退出动画里接着显示最后的。
  const last = useRef(now);
  if (now) last.current = now;
  const set = last.current;
  const [pane, setPane] = useState<Pane>("engines");
  const [query, setQuery] = useState("");
  // Accounts and models live on the Agent page; the old pane id still opens it.
  const accounts = { id: "accounts" as Pane, icon: UserRound, name: () => t.accountsAndModels() };
  const all = [...panes.flat(), accounts];
  const shown = all.filter((p) => matchSettingsPane(p.id, p.name(), query));
  useLayoutEffect(() => {
    const requested = all.find((p) => p.id === set?.pane);
    if (requested) {
      setQuery("");
      setPane(requested.id);
    }
  }, [set?.navigation]);
  // 刚打开时哪个控件都不选中；按 Tab 从头开始。
  const body = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => body.current?.closest<HTMLElement>("[role=dialog]")?.focus({ preventScroll: true }), []);
  const close = () => act(Versta.closeSettings());
  return (
    <Sheet className="settings" aria-label={t.settings()} onDismiss={close}>
      <div className="settings-head" ref={body}>
        <b>{t.settings()}</b>
        <ActionError message={error} />
        <IconButton title={t.close()} onClick={close}><X /></IconButton>
      </div>
      <nav className="settings-nav">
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
                <button key={p.id} className={`row ${p.id === pane || (p.id === "engines" && pane === "accounts") ? "on" : ""}`} onClick={() => setPane(p.id)}>
                  <p.icon />
                  {p.name()}
                </button>
              ))}
          </div>
        ))}
        <span className="grow" />
        {set?.version && (
          <div className="settings-version">
            Versta {set.version}
            {set.updateNote ? t.clauseSeparator() + set.updateNote : ""}
          </div>
        )}
      </nav>
      <div className="settings-page" key={pane}>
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
    </Sheet>
  );
}
