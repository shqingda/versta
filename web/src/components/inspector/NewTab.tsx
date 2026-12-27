import { Globe, Search, SquareTerminal } from "lucide-react";
import { type ReactNode, useContext, useEffect, useMemo, useRef, useState } from "react";
import { Field } from "@versta/ui";
import { act } from "../../actions";
import { PanelContent } from "../../hooks";
import { composing } from "../../keys";
import { messages as t } from "../../locales";
import { type TabMatches, Versta } from "../../mygo";
import { FileIcon, splitPath } from "./FileIcon";
import { Pane } from "./Pane";

type Entry = { key: string; icon: ReactNode; name: string; note?: string; group?: string; run: () => Promise<unknown> };

const host = (url: string) => { try { return new URL(url).host; } catch { return ""; } };

/** 空标签：写网址、文件名或命令，或从正在跑的、刚改过的、最近看过的里挑。 */
export function NewTab() {
  const pane = useContext(PanelContent)?.inspector?.new;
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<{ query: string; matches: TabMatches } | null>(null);
  const [at, setAt] = useState(0);
  const rows = useRef<HTMLDivElement>(null);
  const typed = query.trim();
  useEffect(() => {
    if (!typed) return setFound(null);
    let live = true;
    act(Versta.findTabs(typed).then((matches) => { if (live) setFound({ query: typed, matches }); }));
    return () => { live = false; };
  }, [typed]);
  const entries = useMemo(() => {
    const page = (url: string, title: string, group: string, note = host(url)): Entry =>
      ({ key: group + url, icon: <Globe />, name: title, note: note === title ? undefined : note, group, run: () => Versta.browse("new", 0, url) });
    const file = (path: string, group: string): Entry => {
      const [name, dir] = splitPath(path);
      return { key: group + path, icon: <FileIcon />, name, note: dir, group, run: () => Versta.pickFile(path) };
    };
    if (!typed) return [
      ...(pane?.running ?? []).map((p) => page(p.url, p.title, t.runningPages())),
      ...(pane?.files ?? []).map((path) => file(path, t.changedRecently())),
      ...(pane?.recent ?? []).map((p) => page(p.url, p.title, t.recentPages())),
      { key: "files", icon: <FileIcon dir />, name: t.files(), group: t.open(), run: () => Versta.showInspectorTab("files") },
      { key: "browser", icon: <Globe />, name: t.browser(), group: t.open(), run: () => Versta.browse("new", 0, "") },
      { key: "terminal", icon: <SquareTerminal />, name: t.terminal(), note: "⌃⇧`", group: t.open(), run: () => Versta.terminalAction("new", "") },
    ];
    const m = found?.matches;
    const address = found?.query === typed ? m?.address : undefined;
    return [
      ...(address ? [{ key: "go", icon: <Globe />, name: t.openAddress(typed), run: () => Versta.browse("new", 0, typed) }] : []),
      ...(m?.files ?? []).map((path) => file(path, t.files())),
      ...(m?.pages ?? []).map((p) => page(p.url, p.title, t.recentPages())),
      ...(address ? [] : [{ key: "search", icon: <Search />, name: t.searchWeb(typed), group: " ", run: () => Versta.browse("new", 0, typed) }]),
      { key: "run", icon: <SquareTerminal />, name: t.runCommand(typed), note: "⌘↩", group: " ", run: () => Versta.runInTerminal(typed) },
    ] as Entry[];
  }, [pane, typed, found]);
  const now = Math.min(at, entries.length - 1);
  useEffect(() => { rows.current?.querySelector("[aria-selected=true]")?.scrollIntoView({ block: "nearest" }); }, [now]);
  if (!pane) return null;
  const bar = (
    <Field small className="address" autoFocus role="combobox" aria-expanded aria-controls="new-tab-rows" aria-activedescendant={"new-tab-" + now}
      value={query} placeholder={t.newTabPlaceholder()} aria-label={t.newTabPlaceholder()}
      spellCheck={false} autoCorrect="off" autoCapitalize="off"
      onChange={(e) => { setQuery(e.target.value); setAt(0); }}
      onKeyDown={(e) => {
        if (composing(e.nativeEvent)) return;
        const by = { ArrowUp: -1, ArrowDown: 1 }[e.key];
        if (by) {
          e.preventDefault();
          setAt((now + by + entries.length) % entries.length);
        } else if (e.key === "Enter") {
          e.preventDefault();
          act(e.metaKey && typed ? Versta.runInTerminal(typed) : entries[now]!.run());
        }
      }} />
  );
  return (
    <Pane kind="ntab" bar={bar}>
      <div className="opener">
        <div role="listbox" id="new-tab-rows" aria-label={t.newTab()} ref={rows}>
          {entries.map((x, i) => (
            <div key={x.key} role="presentation">
              {x.group && x.group !== entries[i - 1]?.group && (x.group.trim() ? <h4>{x.group}</h4> : i > 0 && <hr />)}
              <button role="option" id={"new-tab-" + i} aria-selected={i === now} tabIndex={-1} onClick={() => act(x.run())}>
                {x.icon}<span className="ell">{x.name}</span>{x.note && <span className="ell note">{x.note}</span>}
              </button>
            </div>
          ))}
        </div>
      </div>
    </Pane>
  );
}
