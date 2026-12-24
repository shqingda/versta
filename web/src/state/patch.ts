import { appendText, copyIndex } from "./stream";
import type { Op, Patch } from "../mygo";
import type { State, Collection } from "./snapshot";

/** Splice is view.Splice. */
type Splice = { at: number; del: number; ids: string[] };

type CollName = "sessions" | "projects" | "items" | "permissions" | "changes" | "automations";
type SingleName = "app" | "current" | "composer" | "inspector" | "palette" | "autoPage" | "settings";

const collNames: readonly string[] = ["sessions", "projects", "items", "permissions", "changes", "automations"];

/**
 * applyPatch returns the state after p, or null when p does not follow the
 * state's revision and the view has to be read again. Parts that did not
 * change keep their identity, so components reading them do not render.
 */
export function applyPatch(s: State, p: Patch): State | null {
  if (p.rev <= s.rev) return s; // already applied
  if (p.rev !== s.rev + 1) return null;
  const next: State = { ...s, rev: p.rev };
  const touched = new Set<CollName>();
  const ops = p.ops ?? [];
  const append = ops.find(op => op.coll === "items");
  const single = append?.op === "append" && (append.field ?? "text") === "text" &&
    ops.filter(op => op.coll === "items").length === 1;
  for (const op of ops) {
    if (single && op === append) next.items = appendText(s.items, op.id ?? "", String(op.value ?? ""));
    else applyOp(next, op, touched);
  }
  return next;
}

function spliced(order: string[], to: string[] | Splice | null) {
  if (!to || Array.isArray(to)) return to ?? [];
  const next = order.slice();
  next.splice(to.at, to.del, ...to.ids);
  return next;
}

function applyOp(s: State, op: Op, touched: Set<CollName>) {
  if (!collNames.includes(op.coll)) {
    if (op.op === "set") (s as unknown as Record<SingleName, unknown>)[op.coll as SingleName] = op.value ?? null;
    return;
  }
  const name = op.coll as CollName;
  if (!touched.has(name)) {
    // Copy a collection once per patch, before its first change.
    const c = s[name] as Collection<unknown>;
    const byId = name === "items" ? copyIndex(s.items) : { ...c.byId };
    (s[name] as Collection<unknown>) = { order: c.order, byId, structureRev: c.structureRev };
    touched.add(name);
  }
  const c = s[name] as unknown as Collection<Record<string, unknown>>;
  const id = op.id ?? "";
  switch (op.op) {
    case "upsert": {
      const prev = c.byId[id];
      const next = op.value as Record<string, unknown>;
      c.byId[id] = next;
      if (!prev || prev.parent !== next?.parent) c.structureRev++;
      break;
    }
    case "remove":
      if (id in c.byId) {
        delete c.byId[id];
        c.structureRev++;
      }
      break;
    case "append": {
      const field = op.field ?? "text";
      const old = c.byId[id];
      if (old) c.byId[id] = { ...old, [field]: String(old[field] ?? "") + String(op.value ?? "") };
      break;
    }
    case "order":
      c.order = spliced(c.order, op.value as string[] | Splice | null);
      c.structureRev++;
      break;
  }
}
