import { useContext, useLayoutEffect, useRef, useState } from "react";
import { PanelIdentity, PanelSelections, type Values, type Choice } from "./selectionContext";

// Like window zoom, these are local UI preferences. Only a committed message
// can have a key. Never persist the title, Markdown, generated logic or results.
const prefix = "versta.panels.v1.";
const limit = 256;
const validKey = /^[a-f0-9]{32}:[0-9]{1,6}$/;
function clean(raw: unknown): Values {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return {};
  const result: Values = {};
  for (const [k, n] of Object.entries(raw).slice(0, 128)) {
    if (typeof n !== "number" || !Number.isFinite(n)) continue;
    if (/^#[A-Za-z_]\w{0,31}$/.test(k) && Math.abs(n) <= 1e12) result[k] = n;
    else if (Number.isInteger(n) && n >= 0 && n <= 1000 &&
      /^(?:tabs:[\d.]{1,20}|range:[\d.]{1,20}|[\d.]{1,20}\/\d{1,3})$/.test(k) &&
      (!k.startsWith("range:") || n >= 1)) result[k] = n;
  }
  return result;
}

export function loadChoices(key: string): Values {
  try {
    if (validKey.test(key)) {
      const raw = localStorage.getItem(prefix + key);
      if (raw && raw.length <= 8192) return clean(JSON.parse(raw));
    }
  } catch { /* Unavailable or corrupt cache. */ }
  return {};
}

export function saveChoices(key: string, values: Values) {
  if (!validKey.test(key)) return;
  try {
    const raw = localStorage.getItem(prefix + "recent");
    const existing: unknown = raw && raw.length <= 16384 ? JSON.parse(raw) : [];
    const keys = Array.isArray(existing) ? existing.filter(k => typeof k === "string" && validKey.test(k) && k !== key) : [];
    keys.unshift(key);
    for (const old of keys.splice(limit)) localStorage.removeItem(prefix + old);
    localStorage.setItem(prefix + "recent", JSON.stringify(keys));
    localStorage.setItem(prefix + key, JSON.stringify(clean(values)));
  } catch { /* Quota errors must not affect the current transcript. */ }
}

export function useSelections(messageId: string | undefined, panelKey: string) {
  const memory = useContext(PanelSelections);
  const identity = useContext(PanelIdentity);
  const key = identity && identity + ":" + panelKey.split(":", 1)[0];
  const restore = (): Choice => {
    const saved = messageId && memory?.get(messageId)?.get(panelKey);
    if (saved && saved.identity === identity) return saved;
    return { identity, values: key ? loadChoices(key) : {} };
  };
  const [choice, setChoice] = useState(restore);
  if (choice.identity !== identity) {
    // Preserve edits as a live row becomes durable, never across revisions.
    setChoice(!choice.identity ? { ...choice, identity } : restore());
  }
  const pending = useRef<(() => void) | undefined>(undefined);
  useLayoutEffect(() => () => pending.current?.(), [key]);
  useLayoutEffect(() => {
    if (!memory || !messageId || choice.identity !== identity || !Object.keys(choice.values).length) return;
    let panels = memory.get(messageId);
    if (!panels) {
      panels = new Map();
      memory.set(messageId, panels);
    }
    panels.set(panelKey, key ? { identity, values: choice.values } : choice);
    if (!key || !choice.edited) return;
    // Coalesce slider drags. Unmount and pagehide flush exactly once.
    const timer = setTimeout(flush, 180);
    function flush() {
      if (key) saveChoices(key, choice.values);
      cancel();
    }
    function cancel() {
      clearTimeout(timer);
      pending.current = undefined;
      window.removeEventListener("pagehide", flush);
    }
    pending.current = flush;
    window.addEventListener("pagehide", flush);
    return cancel;
  }, [memory, messageId, panelKey, identity, key, choice]);
  return [choice.values, (update: (prev: Values) => Values) =>
    setChoice(prev => ({ identity, edited: true, values: update(prev.values) }))] as const;
}
