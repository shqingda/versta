// The page's copy of the view that Go keeps (package view). It applies the
// patches of the "view" event in order, by ID, and holds nothing of its own:
// every decision about what to show is made in Go.
import { isMyGo } from "mygo-runtime";
import { events, Versta, type Op, type Patch, type View } from "./mygo";

type Listener = () => void;

/** The collections of the view: members by ID, and their order. */
export interface Collection<T> {
  order: string[];
  byId: Record<string, T>;
}

/** The view as the page holds it. */
export interface State {
  rev: number;
  app: View["app"];
  current: View["current"];
  composer: View["composer"];
  sessions: Collection<View["sessions"][number]>;
  projects: Collection<View["projects"][number]>;
  items: Collection<View["items"][number]>;
  permissions: Collection<View["permissions"][number]>;
}

type CollName = "sessions" | "projects" | "items" | "permissions";
type SingleName = "app" | "current" | "composer";

const collNames: readonly string[] = ["sessions", "projects", "items", "permissions"];

/** collection keys a list by the ID Go gives its members (key() in Go). */
function collection<T>(list: T[] | null | undefined, key: (it: T) => string): Collection<T> {
  const byId: Record<string, T> = {};
  const order: string[] = [];
  for (const it of list ?? []) {
    byId[key(it)] = it;
    order.push(key(it));
  }
  return { order, byId };
}

const byId = <T extends { id: string }>(it: T) => it.id;

/** fromView makes the page's state of a whole view, from Versta.snapshot. */
export function fromView(v: View): State {
  return {
    rev: v.rev,
    app: v.app,
    current: v.current,
    composer: v.composer,
    sessions: collection(v.sessions, byId),
    projects: collection(v.projects, (p) => p.cwd),
    items: collection(v.items, byId),
    permissions: collection(v.permissions, byId),
  };
}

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
  for (const op of p.ops ?? []) applyOp(next, op, touched);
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
    (s[name] as Collection<unknown>) = { order: c.order, byId: { ...c.byId } };
    touched.add(name);
  }
  const c = s[name] as unknown as Collection<Record<string, unknown>>;
  const id = op.id ?? "";
  switch (op.op) {
    case "upsert":
      c.byId[id] = op.value as Record<string, unknown>;
      break;
    case "remove":
      delete c.byId[id];
      break;
    case "append": {
      const field = op.field ?? "text";
      const old = c.byId[id];
      if (old) c.byId[id] = { ...old, [field]: String(old[field] ?? "") + String(op.value ?? "") };
      break;
    }
    case "order":
      c.order = (op.value as string[] | null) ?? [];
      break;
  }
}

let state: State | null = null;
const listeners = new Set<Listener>();

function set(next: State) {
  if (next === state) return;
  state = next;
  for (const l of listeners) l();
}

async function resync() {
  set(fromView(await Versta.snapshot()));
}

/** subscribe and getState are for useSyncExternalStore. */
export function subscribe(l: Listener): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}

export function getState(): State | null {
  return state;
}

/** start reads the view and keeps it in step with Go. */
export function start() {
  if (!isMyGo()) return; // a browser tab of the dev server has no Go
  let syncing = true;
  const queued: Patch[] = [];
  events.view.on((p) => {
    if (syncing || !state) {
      queued.push(p);
      return;
    }
    const next = applyPatch(state, p);
    if (next) set(next);
    else void resync();
  });
  void Versta.snapshot().then((v) => {
    let s = fromView(v);
    for (const p of queued) s = applyPatch(s, p) ?? s;
    syncing = false;
    set(s);
  });
}
