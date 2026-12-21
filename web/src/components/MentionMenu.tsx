import { MenuItem, Popover, moved, usePresence } from "@versta/ui";
import { useEffect, useRef } from "react";
import { Bot, FileText, Folder, MessageSquare, Plug } from "lucide-react";
import { messages as t } from "../locales";
import { bi } from "../prefs";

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

export function formatMentionToken(raw: string): string {
  const tab = raw.indexOf("\t");
  const value = tab >= 0 ? raw.slice(0, tab) : raw;
  const extra = tab >= 0 ? raw.slice(tab + 1).trim() : "";
  if (value.startsWith("session:")) {
    const clean = extra.replace(/\s+/g, "-").slice(0, 28);
    const prefix = bi("会话:", "session:");
    return prefix + (clean || value.slice(8, 16));
  }
  return value;
}

export function mentionFilePath(token: string): string | undefined {
  const path = token.slice(1);
  if (!path || path.startsWith("会话:") || path.startsWith("session:") || path.startsWith("/")) return;
  return parseMention(path).kind === "file" ? path : undefined;
}

function parseMention(raw: string): { value: string; kind: "dir" | "session" | "agent" | "mcp" | "file"; label: string; sub: string } {
  const tab = raw.indexOf("\t");
  const value = tab >= 0 ? raw.slice(0, tab) : raw;
  const extra = tab >= 0 ? raw.slice(tab + 1) : "";
  if (value.startsWith("session:")) {
    return { value, kind: "session", label: extra || value.slice(8, 16), sub: bi("会话", "Session") };
  }
  if (value.startsWith("agent:")) {
    return { value, kind: "agent", label: value.slice(6), sub: "Agent" };
  }
  if (value.includes("://")) {
    const colon = value.indexOf(":");
    return { value, kind: "mcp", label: value.slice(colon + 1), sub: value.slice(0, colon) };
  }
  if (value.endsWith("/")) {
    const trimmed = value.slice(0, -1);
    const slash = trimmed.lastIndexOf("/");
    const base = slash >= 0 ? trimmed.slice(slash + 1) : trimmed;
    const dir = slash >= 0 ? trimmed.slice(0, slash) : "";
    return { value, kind: "dir", label: base, sub: dir };
  }
  const slash = value.lastIndexOf("/");
  const base = slash >= 0 ? value.slice(slash + 1) : value;
  const dir = slash >= 0 ? value.slice(0, slash) : "";
  return { value, kind: "file", label: base, sub: dir };
}

/**
 * MentionMenu grows from the composer when typing @ to reference project files, folders, sessions, agents, and MCP resources.
 */
export function MentionMenu({ items, sel, onSelect, onPick }: { items: string[]; sel: number; onSelect: (i: number) => void; onPick: (path: string) => void }) {
  const pop = usePresence(items.length ? items : null);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const row = list.current?.querySelector(".pi.hl");
    if (row) row.scrollIntoView({ block: "nearest" });
    else list.current?.scrollTo(0, 0);
  }, [sel]);
  if (!pop.shown) return null;
  return (
    <Popover motion className="slash" ref={pop.ref} hidden={pop.hidden} role="listbox">
      <div className="plist" ref={list}>
        {pop.shown.map((raw, i) => {
          const item = parseMention(raw);
          const Icon =
            item.kind === "dir" ? Folder
              : item.kind === "session" ? MessageSquare
              : item.kind === "agent" ? Bot
              : item.kind === "mcp" ? Plug
              : FileText;
          return (
            <MenuItem
              key={raw}
              role="option"
              aria-selected={i === sel}
              className={`${i === sel ? "hl" : ""}`}
              onPointerMove={(e) => moved(e) && i !== sel && onSelect(i)}
              onPointerDown={(e) => e.preventDefault()}
              onClick={() => onPick(raw)}
            >
              <Icon style={{ width: 14, height: 14, flex: "none", color: "var(--label2)" }} />
              <span
                className="ell"
                style={{
                  font: item.kind === "session" ? "500 12.5px var(--font-ui)" : "500 12.5px var(--font-mono)",
                  flex: item.kind === "session" ? "0 1 auto" : "none",
                }}
              >
                {item.label}
              </span>
              {item.sub && <span className="d ell">{item.sub}</span>}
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
