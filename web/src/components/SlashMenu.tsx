import { MenuItem, Popover, moved, usePresence } from "@versta/ui";
import { useEffect, useRef, type CSSProperties } from "react";
import { messages as t } from "../locales";
import type { SlashCommand } from "../mygo";

export interface SlashMatch {
  start: number;
  end: number;
  query: string;
}

/**
 * slashQuery returns the /command token immediately before the cursor
 * when / is at the start of the text or preceded by whitespace.
 */
export function slashQuery(text: string, cursor?: number): SlashMatch | null {
  const pos = Math.max(0, Math.min(cursor ?? text.length, text.length));
  const before = text.slice(0, pos);
  const slash = before.lastIndexOf("/");
  if (slash < 0) return null;
  if (slash > 0 && !/\s/.test(before[slash - 1]!)) return null;
  const q = before.slice(slash + 1);
  if (/\s/.test(q)) return null;
  return { start: slash, end: pos, query: q.toLowerCase() };
}

/** matching are Go's commands whose name starts with the query, in Go's order. */
export function matching(commands: SlashCommand[] | undefined, q: string | null): SlashCommand[] {
  if (q == null || !commands) return [];
  return commands.filter((c) => c.name.startsWith(q));
}

/**
 * SlashMenu grows from the composer while the draft is a / word: the
 * commands Go offers now, each with what it does. The composer moves the
 * highlight and runs the pick. The names' column is as wide as the longest
 * of all, up to a limit, so that it holds still as the list narrows.
 */
export function SlashMenu({ items, all, sel, onSelect, onPick }: { items: SlashCommand[]; all: SlashCommand[]; sel: number; onSelect: (i: number) => void; onPick: (c: SlashCommand) => void }) {
  const pop = usePresence(items.length ? items : null);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const row = list.current?.querySelector(".pi.hl");
    if (row) row.scrollIntoView({ block: "nearest" });
    else list.current?.scrollTo(0, 0);
  }, [sel]);
  if (!pop.shown) return null;
  const width = Math.min(26, Math.max(...all.map((c) => c.name.length + 1), 8)) + 2;
  return (
    <Popover motion className="slash" ref={pop.ref} hidden={pop.hidden} role="listbox">
      <div className="plist" ref={list} style={{ "--cmd": width + "ch" } as CSSProperties}>
        {pop.shown.map((c, i) => (
          <MenuItem
            key={c.name}
            role="option"
            aria-selected={i === sel}
            className={`${i === sel ? "hl" : ""}`}
            onPointerMove={(e) => moved(e) && i !== sel && onSelect(i)}
            onPointerDown={(e) => e.preventDefault()}
            onClick={() => onPick(c)}
          >
            <span className="cmd ell" title={"/" + c.name}>/{c.name}</span>
            <span className="d ell" title={c.description}>{c.description}</span>
          </MenuItem>
        ))}
      </div>
      <div className="phint">
        <span>↑↓ {t.select()}</span>
        <span>↩ {t.runIt()}</span>
        <span>⇥ {t.completeIt()}</span>
        <span>esc {t.close()}</span>
      </div>
    </Popover>
  );
}
