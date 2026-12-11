import { useEffect, useRef } from "react";
import { messages as t } from "../locales";
import type { SlashCommand } from "../mygo";
import { usePresence } from "../motion";

/** slashQuery is the word after a draft's /, when the draft is only that. */
export function slashQuery(text: string): string | null {
  if (!text.startsWith("/") || /\s/.test(text)) return null;
  return text.slice(1).toLowerCase();
}

/** matching are Go's commands whose name starts with the query, in Go's order. */
export function matching(commands: SlashCommand[] | undefined, q: string | null): SlashCommand[] {
  if (q == null || !commands) return [];
  return commands.filter((c) => c.name.startsWith(q));
}

/**
 * SlashMenu grows from the composer while the draft is a / word: the
 * commands Go offers now, each with what it does. The composer moves the
 * highlight and runs the pick.
 */
export function SlashMenu({ items, sel, onPick }: { items: SlashCommand[]; sel: number; onPick: (c: SlashCommand) => void }) {
  const pop = usePresence(items.length ? items : null);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    list.current?.querySelector(".pi.hl")?.scrollIntoView({ block: "nearest" });
  }, [sel]);
  if (!pop.shown) return null;
  return (
    <div className="pop lg slash m-pop" ref={pop.ref} hidden={pop.hidden} role="listbox">
      <div className="plist" ref={list}>
        {pop.shown.map((c, i) => (
          <button
            key={c.name}
            role="option"
            aria-selected={i === sel}
            className={`pi ${i === sel ? "hl" : ""}`}
            onPointerDown={(e) => e.preventDefault()}
            onClick={() => onPick(c)}
          >
            <span className="cmd">/{c.name}</span>
            <span className="d ell">{c.description}</span>
          </button>
        ))}
      </div>
      <div className="phint">
        <span>↑↓ {t.select()}</span>
        <span>↩ {t.runIt()}</span>
        <span>⇥ {t.completeIt()}</span>
        <span>esc {t.close()}</span>
      </div>
    </div>
  );
}
