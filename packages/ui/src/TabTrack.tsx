import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from "react";
import { X } from "lucide-react";
import { settled } from "./motion";

type ID = string | number;
export type TrackTab<T extends ID> = { id: T; name: string; tip?: string };

/**
 * TabTrack is a bar of tabs that open and close, after Safari's: one track
 * in equal parts, with a pill under the tab in front. onCurrent is a click
 * on that one, end what it has at its end, and children lie over the track.
 */
export function TabTrack<T extends ID>({ tabs, active, onSelect, onClose, onCurrent, closeTitle, end, children }: {
  tabs: TrackTab<T>[];
  active?: T;
  onSelect: (id: T) => void;
  onClose: (id: T) => void;
  onCurrent?: () => void;
  closeTitle: string;
  end?: ReactNode;
  children?: ReactNode;
}) {
  const strip = useRef<HTMLDivElement>(null);
  const rows = useLeaving(tabs, strip);
  // The tab in front stays in view, also as it grows.
  useEffect(() => {
    const tab = strip.current?.querySelector(".wt.on");
    if (!tab) return;
    const size = new ResizeObserver(() => tab.scrollIntoView({ inline: "nearest", block: "nearest" }));
    size.observe(tab);
    size.observe(strip.current!);
    return () => size.disconnect();
  }, [active]);
  const style = { "--n": Math.max(tabs.length, 1), "--i": Math.max(tabs.findIndex((x) => x.id === active), 0) } as CSSProperties;
  const step = (by: number) => {
    const next = (tabs.findIndex((x) => x.id === active) + by + tabs.length) % tabs.length;
    strip.current?.querySelectorAll<HTMLElement>(".wt:not([data-leaving]) > [role=tab]")[next]?.focus();
    onSelect(tabs[next]!.id);
  };
  return (
    <div className="wtabs" style={style}>
      <div className="strip" role="tablist" ref={strip}>
        {tabs.some((x) => x.id === active) && <span className="pill" aria-hidden />}
        {rows.map(({ row, leaving }) => {
          const on = row.id === active;
          return (
            <span key={row.id} className={`wt ${on ? "on" : ""}`} data-leaving={leaving || undefined} inert={leaving}
              onAuxClick={(e) => { if (e.button === 1) onClose(row.id); }}>
              <button role="tab" aria-selected={on} tabIndex={on || active === undefined ? 0 : -1} title={row.tip ?? row.name}
                onClick={() => on ? onCurrent?.() : onSelect(row.id)}
                onKeyDown={(e) => {
                  const by = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
                  if (!by || e.metaKey || e.ctrlKey || e.altKey) return;
                  e.preventDefault();
                  step(by);
                }}>
                <span className="ell">{row.name}</span>
              </button>
              <button className="x" title={closeTitle} onClick={() => onClose(row.id)}><X /></button>
              {on && end}
            </span>
          );
        })}
      </div>
      {children}
    </div>
  );
}

/** useLeaving keeps tabs that were closed where they were until they have shrunk away. */
export function useLeaving<T extends { id: ID }>(tabs: T[], strip: RefObject<HTMLElement | null>, keepLast = false) {
  const [, redraw] = useState(0);
  const rows = tabs.map((row) => ({ row, leaving: false }));
  const last = useRef(rows);
  const ids = new Set(tabs.map((x) => x.id));
  last.current.forEach((x, i) => {
    if (!ids.has(x.row.id) && (keepLast || tabs.length > 0)) rows.splice(Math.min(i, rows.length), 0, { row: x.row, leaving: true });
  });
  const gone = JSON.stringify(rows.filter((x) => x.leaving).map((x) => x.row.id));
  useLayoutEffect(() => { last.current = rows; });
  useEffect(() => {
    if (gone === "[]" || !strip.current) return;
    let live = true;
    void settled(strip.current!).then(() => {
      if (!live) return;
      last.current = last.current.filter((x) => !x.leaving);
      redraw((n) => n + 1);
    });
    return () => { live = false; };
  }, [gone]); // eslint-disable-line react-hooks/exhaustive-deps
  return rows;
}
