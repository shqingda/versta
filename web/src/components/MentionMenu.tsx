import { MenuItem, Popover } from "./UI";
import { useEffect, useRef } from "react";
import { FileText } from "lucide-react";
import { messages as t } from "../locales";
import { usePresence } from "../motion";

export interface MentionMatch {
  start: number;
  end: number;
  query: string;
}

/**
 * mentionQuery returns the @-mention token immediately before the cursor
 * when @ is at the start of the text or preceded by whitespace.
 */
export function mentionQuery(text: string, cursor: number): MentionMatch | null {
  const pos = Math.max(0, Math.min(cursor, text.length));
  const before = text.slice(0, pos);
  const at = Math.max(before.lastIndexOf("@"), before.lastIndexOf("＠"));
  if (at < 0) return null;
  if (at > 0 && !/\s/.test(before[at - 1]!)) return null;
  const q = before.slice(at + 1);
  if (/\s/.test(q)) return null;
  return { start: at, end: pos, query: q };
}

/**
 * MentionMenu grows from the composer when typing @ to reference project files.
 */
export function MentionMenu({ items, sel, onPick }: { items: string[]; sel: number; onPick: (path: string) => void }) {
  const pop = usePresence(items.length ? items : null);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    list.current?.querySelector(".pi.hl")?.scrollIntoView({ block: "nearest" });
  }, [sel]);
  if (!pop.shown) return null;
  return (
    <Popover motion className="slash" ref={pop.ref} hidden={pop.hidden} role="listbox">
      <div className="plist" ref={list}>
        {pop.shown.map((p, i) => {
          const slash = p.lastIndexOf("/");
          const base = slash >= 0 ? p.slice(slash + 1) : p;
          const dir = slash >= 0 ? p.slice(0, slash) : "";
          return (
            <MenuItem
              key={p}
              role="option"
              aria-selected={i === sel}
              className={`${i === sel ? "hl" : ""}`}
              onPointerDown={(e) => e.preventDefault()}
              onClick={() => onPick(p)}
            >
              <FileText style={{ width: 14, height: 14, flex: "none", color: "var(--label2)" }} />
              <span style={{ font: "500 12.5px var(--font-mono)", flex: "none" }}>{base}</span>
              {dir && <span className="d ell">{dir}</span>}
            </MenuItem>
          );
        })}
      </div>
      <div className="phint">
        <span>↑↓ {t.select()}</span>
        <span>↩ {t.completeIt()}</span>
        <span>esc {t.close()}</span>
      </div>
    </Popover>
  );
}
