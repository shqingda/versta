import type { View } from "../mygo";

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
