import type { Item } from "../mygo";
import type { State } from "./snapshot";

type Items = State["items"];
type Edit = { base: Items["byId"]; item: Item };

// A burst typically changes only one reply. Keep one replacement over a flat
// index, never a chain of old snapshots. Consumers of the full dictionary
// still see an ordinary, enumerable record, materialized at most once.
const edits = new WeakMap<Items, Edit>();

export function itemAt(items: Items, id: string) {
  const edit = edits.get(items);
  return edit?.item.id === id ? edit.item : (edit?.base ?? items.byId)[id];
}

export function copyIndex(items: Items) {
  const edit = edits.get(items);
  return edit ? { ...edit.base, [edit.item.id]: edit.item } : { ...items.byId };
}

export function appendText(items: Items, id: string, suffix: string): Items {
  const old = itemAt(items, id);
  if (!old) return items;
  const edit = edits.get(items);
  const base = edit?.item.id === id ? edit.base : items.byId;
  const item = { ...old, text: (old.text ?? "") + suffix };
  let index: Items["byId"] | undefined;
  const next = {
    order: items.order,
    structureRev: items.structureRev,
    get byId() { return index ??= { ...base, [id]: item }; },
  };
  edits.set(next, { base, item });
  return next;
}
