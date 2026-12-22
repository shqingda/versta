import { MenuItem, Popover, useLayer } from "@versta/ui";
import { useEffect, useRef, useState } from "react";
import { ChevronRight, Clock, File, Pencil, Pin, Settings, Square, Trash2, Copy, Archive, CornerDownRight, Cpu, FolderPlus, GitFork, MessageSquare, PanelRight, Search, Shield, Sparkles, SquarePen, SquareTerminal, TextSearch } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type PaletteRow, type PaletteView } from "../mygo";
import { useView } from "../hooks";
import { act } from "../actions";
import { composing } from "../keys";

const icons = {
  clock: Clock, file: File, edit: Pencil, pin: Pin, settings: Settings, stop: Square, trash: Trash2, copy: Copy,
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
 * what matches; the page keeps only the highlighted row. It comes and goes
 * at once, without motion.
 */
export function Palette() {
  const pal = useView((s) => s.palette);
  if (!pal) return null;
  return <SearchDialog pal={pal} />;
}

function SearchDialog({pal}: {pal: PaletteView}) {
  const ref = useLayer<HTMLDivElement>(undefined, false);
  return (
    <>
      <div className="scrim faint" onPointerDown={() => act(Versta.showPalette(false))} />
      <Popover
        className="pal" ref={ref} aria-modal="true"
        role="dialog"
        aria-label={t.search()}
        // The input keeps the focus, and with it the keys.
        onMouseDown={(e) => {
          if (!(e.target instanceof HTMLInputElement)) e.preventDefault();
        }}
      >
        <Body key={pal.mode ?? ""} pal={pal} />
      </Popover>
    </>
  );
}

function Body({ pal }: { pal: PaletteView }) {
  const [query, setQuery] = useState(pal.query);
  const [picked, setSel] = useState(0);
  const list = useRef<HTMLDivElement>(null);
  const rows = pal.rows;
  const sel = Math.max(0, Math.min(picked, rows.length - 1));

  // The rows are those of pal.query: ask again when it is not what is typed.
  const stale = query !== pal.query;
  useEffect(() => { if (pal.mode === "findfile" && !pal.query) act(Versta.searchPalette("")); }, [pal.mode]);
  useEffect(() => {
    setSel(0);
    if (!stale) return;
    const id = setTimeout(() => act(Versta.searchPalette(query)), 120);
    return () => clearTimeout(id);
  }, [query]); // eslint-disable-line react-hooks/exhaustive-deps
  // Return before the rows are in runs the first one when they are.
  const [enter, setEnter] = useState(false);
  useEffect(() => {
    if (!enter || stale) return;
    setEnter(false);
    run(rows[0]);
  }, [enter, stale]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    list.current?.querySelector(".pi.hl")?.scrollIntoView({ block: "nearest" });
  }, [sel]);

  const run = (r: PaletteRow | undefined) => {
    if (!r) return;
    if (r.id === "c:export") {
      act(Versta.showPalette(false));
      act(Versta.sessionMarkdown().then((md) => navigator.clipboard.writeText(md)));
      return;
    }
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
          autoFocus role="combobox" aria-autocomplete="list" aria-controls="palette-list" aria-expanded="true"
          aria-label={pal.mode === "findfile" ? t.searchFileName() : t.search()}
          aria-activedescendant={!stale && rows[sel] ? "palette-row-" + sel : undefined}
          value={query}
          placeholder={pal.agent ? t.searchProviders(pal.agent) : pal.mode === "agents" ? t.switchAgent() : pal.mode === "findfile" ? t.searchFileName() : pal.mode === "effort" ? t.reasoningEffort() : pal.mode === "models" ? t.paletteModelsPlaceholder() : pal.mode === "modes" ? t.palettePickMode() : t.palettePlaceholder()}
          onChange={(e) => {
            setEnter(false);
            setQuery(e.target.value);
          }}
          onKeyDown={(e) => {
            if (composing(e.nativeEvent)) return; // the input method's keys
            if (e.key === "ArrowDown") {
              e.preventDefault();
              setSel(Math.min(sel + 1, rows.length - 1));
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              setSel(Math.max(sel - 1, 0));
            } else if (e.key === "Enter") {
              e.preventDefault();
              if (stale) {
                setEnter(true);
                act(Versta.searchPalette(query));
              } else run(rows[sel]);
            } else if (pal.agent && !query && (e.key === "Backspace" || e.key === "ArrowLeft")) {
              e.preventDefault();
              act(Versta.runPalette("c:agent"));
            } else if (e.key === "Escape") {
              e.preventDefault();
              act(Versta.showPalette(false));
            }
          }}
        />
      </div>
      <div className="plist" id="palette-list" role="listbox" aria-label={t.search()} aria-busy={stale} ref={list}>
        {rows.map((r, i) => {
          const Icon = icons[r.icon as keyof typeof icons] ?? SquareTerminal;
          return (
            <div key={r.id + i}>
              {(i === 0 || rows[i - 1]!.section !== r.section) && <div className="ph2">{r.section}</div>}
              <MenuItem role="option" tabIndex={-1} id={"palette-row-" + i} aria-selected={i === sel && !stale} className={`${i === sel ? "hl" : ""}`} onPointerEnter={() => setSel(i)} onClick={() => run(r)}>
                <Icon />
                <span className="ell">{r.title}</span>
                {r.detail && <span className="s ell">{r.detail}</span>}
                {r.right && <span className="r">{r.right}</span>}
                {r.more && <ChevronRight className="more" aria-hidden />}
              </MenuItem>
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
