import type { AppEvent, AppFrame } from "./appTree";
import type { Selections } from "./selectionContext";

// Only coalesce adjacent changes to the same control. A click must see all preceding changes.
export function enqueue(queue: AppEvent[], event: AppEvent) {
  const last = queue.at(-1);
  if (event.type === "inputs" && last?.type === "inputs" ||
    event.type === "change" && last?.type === "change" && event.id === last.id) {
    return [...queue.slice(0, -1), event];
  }
  return [...queue, event];
}

// Scope to the lifetime of the transcript. Do not put arbitrary user text, project metadata,
// execution rights or generated state into localStorage. A remount always needs a new click.
type Snapshot = { frame: AppFrame; source: string };
const history = new WeakMap<Selections, Map<string, Snapshot>>();
export function previous(owner: Selections | null, identity: string, source: string) {
  const item = identity && owner ? history.get(owner)?.get(identity) : undefined;
  return item?.source === source ? item.frame : undefined;
}
export function remember(owner: Selections | null, identity: string, source: string, frame: AppFrame | undefined) {
  if (!owner || !identity) return;
  let entries = history.get(owner);
  if (!entries) history.set(owner, entries = new Map());
  entries.delete(identity);
  if (frame) entries.set(identity, { source, frame });
  if (entries.size > 24) entries.delete(entries.keys().next().value!);
}

// A double-click can arrive before the worker has disabled or replaced a
// control. Check again against the last committed view at dispatch time.
export function acceptsEvent(nodes: AppFrame["view"], event: AppEvent): boolean {
  if (event.type !== "click" && event.type !== "change") return true;
  return nodes.some(node => {
    if (node.type === "row" || node.type === "stack" || node.type === "grid") return acceptsEvent(node.children, event);
    if (node.type === "drawing") return event.type === "click" && node.items.some(i => i.id === event.id);
    if (!("id" in node) || node.id !== event.id || node.disabled) return false;
    if (node.type === "button") return event.type === "click";
    if (event.type !== "change" || typeof node.value !== typeof event.value) return false;
    if (node.type === "select") return node.options.includes(String(event.value));
    if (node.type === "range") return Number(event.value) >= node.min && Number(event.value) <= node.max;
    return true;
  });
}
