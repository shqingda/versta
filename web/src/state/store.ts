// The page's copy of the view that Go keeps (package view). It applies the
// patches of the "view" event in order, by ID, and holds nothing of its own:
// every decision about what to show is made in Go.
import { isMyGo } from "mygo-runtime";
import { type Patch, type View } from "../mygo";

import { fromView, type State } from "./snapshot";
import { applyPatch } from "./patch";
import { synchronize } from "./sync";

type Listener = () => void;

let state: State | null = null;
const listeners = new Set<Listener>();

function set(next: State) {
  if (next === state) return;
  state = next;
  for (const l of listeners) l();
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
  return ready ??= synchronize(set);
}

let ready: Promise<void> | undefined;

async function preview() {
  const q = new URLSearchParams(location.search);
  // ?scene=busy shows a state view/scenes_test.go makes, en-busy the same in
  // English; ?view=inspector shows one kept by hand.
  const views = import.meta.glob<{ default: View }>(["../testdata/scenes/*.json", "../testdata/{signin,empty,question,inspector,inspector-commit,inspector-files,inspector-terminal,inspector-browser,palette}.json"]);
  const load = views[`../testdata/scenes/${q.get("scene")}.json`] ?? views[`../testdata/${q.get("view")}.json`];
  if (load) {
    set(fromView((await load()).default));
    return;
  }
  const at = q.get("preview");
  if (at == null) return;
  const { default: rec } = await import("../testdata/session.json");
  const patches = rec.patches as unknown as Patch[];
  let s = fromView({ ...(rec.view as unknown as View), rev: 0, current: null, sessions: [], projects: [], items: [], permissions: [], changes: [], automations: [] });
  for (const p of patches.slice(0, Number(at) || patches.length)) s = applyPatch(s, p) ?? s;
  set(s);
}
