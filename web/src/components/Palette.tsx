import { useEffect, useRef, useState } from "react";
import { Archive, CornerDownRight, Cpu, FolderPlus, GitFork, MessageSquare, PanelRight, Search, Shield, Sparkles, SquarePen, SquareTerminal, TextSearch } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type PaletteRow } from "../mygo";
import { useView } from "../hooks";
import { usePresence } from "../motion";
import { act } from "../actions";

const icons = {
  next: CornerDownRight,
  session: MessageSquare,
  message: TextSearch,
  new: SquarePen,
  panel: PanelRight,
  shield: Shield,
  fork: GitFork,
  sparkles: Sparkles,
  archive: Archive,
  folder: FolderPlus,
  cpu: Cpu,
  terminal: SquareTerminal,
} as const;

/**
 * Palette is ⌘K: one place to find sessions and run commands. Go decides
 * what matches; the page keeps only the highlighted row.
 */
export function Palette() {
  const pal = useView((s) => s.palette);
  const sheet = usePresence(pal);
  const scrim = usePresence(pal ? true : null);
  return (
    <>
      {scrim.shown && <div className="scrim faint m-scrim" ref={scrim.ref} hidden={scrim.hidden} onPointerDown={() => act(Versta.showPalette(false))} />}
      {sheet.shown && (
        <div className="pop lg pal m-sheet" ref={sheet.ref} hidden={sheet.hidden} role="dialog" aria-label={t.search()}>
          <Body key={pal?.mode ?? ""} />
        </div>
      )}
    </>
  );
}

function Body() {
  const pal = useView((s) => s.palette);
  const [query, setQuery] = useState(pal?.query ?? "");
  const [sel, setSel] = useState(0);
  const list = useRef<HTMLDivElement>(null);
  const rows = pal?.rows ?? [];

  useEffect(() => {
    const id = setTimeout(() => act(Versta.searchPalette(query)), 120);
    setSel(0);
    return () => clearTimeout(id);
  }, [query]);
  useEffect(() => {
    list.current?.querySelector(".pi.hl")?.scrollIntoView({ block: "nearest" });
  }, [sel]);

  const run = (r: PaletteRow | undefined) => {
    if (!r) return;
    if (r.id === "c:folder") {
      act(Versta.showPalette(false));
      act(Versta.chooseFolder());
      return;
    }
    act(Versta.runPalette(r.id));
  };

  return (
    <>
      <div className="in">
        <Search />
        <input
          autoFocus
          value={query}
          placeholder={pal?.mode === "models" ? t.paletteModelsPlaceholder() : pal?.mode === "modes" ? t.palettePickMode() : t.palettePlaceholder()}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "ArrowDown") {
              e.preventDefault();
              setSel((i) => Math.min(i + 1, rows.length - 1));
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              setSel((i) => Math.max(i - 1, 0));
            } else if (e.key === "Enter" && !e.nativeEvent.isComposing) {
              e.preventDefault();
              run(rows[sel]);
            } else if (e.key === "Escape") {
              e.preventDefault();
              act(Versta.showPalette(false));
            }
          }}
        />
      </div>
      <div className="plist" ref={list}>
        {rows.map((r, i) => {
          const Icon = icons[r.icon as keyof typeof icons] ?? SquareTerminal;
          return (
            <div key={r.id + i}>
              {(i === 0 || rows[i - 1]!.section !== r.section) && <div className="ph2">{r.section}</div>}
              <button className={`pi ${i === sel ? "hl" : ""}`} onPointerEnter={() => setSel(i)} onClick={() => run(r)}>
                <Icon />
                <span className="ell">{r.title}</span>
                {r.detail && <span className="s ell">{r.detail}</span>}
                {r.right && <span className="r">{r.right}</span>}
              </button>
            </div>
          );
        })}
      </div>
      <div className="phint">
        <span>↑↓ {t.select()}</span>
        <span>↩ {t.open()}</span>
        <span>esc {t.close()}</span>
      </div>
    </>
  );
}
