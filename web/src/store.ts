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
  /** Increments only when order, membership, or parent links change (not text-only appends). */
  structureRev: number;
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
  inspector: View["inspector"];
  changes: Collection<View["changes"][number]>;
  palette: View["palette"];
  autoPage: View["autoPage"];
  automations: Collection<View["automations"][number]>;
  settings: View["settings"];
}

type CollName = "sessions" | "projects" | "items" | "permissions" | "changes" | "automations";
type SingleName = "app" | "current" | "composer" | "inspector" | "palette" | "autoPage" | "settings";

const collNames: readonly string[] = ["sessions", "projects", "items", "permissions", "changes", "automations"];

/** collection keys a list by the ID Go gives its members (key() in Go). */
function collection<T>(list: T[] | null | undefined, key: (it: T) => string): Collection<T> {
  const byId: Record<string, T> = {};
  const order: string[] = [];
  for (const it of list ?? []) {
    byId[key(it)] = it;
    order.push(key(it));
  }
  return { order, byId, structureRev: 0 };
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
    inspector: v.inspector,
    changes: collection(v.changes, byId),
    palette: v.palette,
    autoPage: v.autoPage,
    automations: collection(v.automations, byId),
    settings: v.settings,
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
    (s[name] as Collection<unknown>) = { order: c.order, byId: { ...c.byId }, structureRev: c.structureRev };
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
      c.order = (op.value as string[] | null) ?? [];
      c.structureRev++;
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

/** start reads the view and keeps it in step with Go; it resolves once the view is in. */
export async function start(): Promise<void> {
  if (!isMyGo()) {
    // A browser tab of the dev server has no Go. For working on the layout,
    // ?preview=N shows the recorded session (testdata) as of patch N.
    if (import.meta.env.DEV) await preview();
    return;
  }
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
  let s = fromView(await Versta.snapshot());
  for (const p of queued) s = applyPatch(s, p) ?? s;
  syncing = false;
  set(s);
}

async function preview() {
  const q = new URLSearchParams(location.search);
  // ?view=settings or ?view=automations shows a view a Go test kept.
  const views = import.meta.glob<{ default: View }>("./testdata/{settings,settings-look,signin,extensions,empty,automations,new,question,inspector,inspector-commit,inspector-files,inspector-terminal,inspector-browser,palette}.json");
  const load = views[`./testdata/${q.get("view")}.json`];
  if (load) {
    set(fromView((await load()).default));
    return;
  }
  const at = q.get("preview");
  if (at == null) return;
  const { default: rec } = await import("./testdata/session.json");
  const patches = rec.patches as unknown as Patch[];
  let s = fromView({ ...(rec.view as unknown as View), rev: 0, current: null, sessions: [], projects: [], items: [], permissions: [], changes: [], automations: [] });
  for (const p of patches.slice(0, Number(at) || patches.length)) s = applyPatch(s, p) ?? s;
  set(s);
}
