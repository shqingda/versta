// The page's copy of the view, built from patches alone, must equal the
// view Go holds. The stream is recorded from Go's own test of a session
// (go test ./view -run TestSessionThroughTheView -record).
import { describe, expect, it } from "vitest";
import session from "./testdata/session.json";
import { applyPatch, fromView, type State } from "./store";
import type { Patch, View } from "./mygo";

const empty: View = {
  rev: 0,
  app: session.view.app as View["app"],
  current: null,
  composer: { ...session.view.composer, canEdit: true } as View["composer"],
  sessions: [],
  projects: [],
  items: [],
  permissions: [],
  inspector: null,
  changes: [],
  palette: null,
  autoPage: null,
  automations: [],
  settings: null,
};

const plain = (s: State) => ({
  rev: s.rev,
  app: s.app,
  current: s.current,
  composer: s.composer,
  sessions: s.sessions.order.map((id) => s.sessions.byId[id]),
  projects: s.projects.order.map((id) => s.projects.byId[id]),
  items: s.items.order.map((id) => s.items.byId[id]),
  permissions: s.permissions.order.map((id) => s.permissions.byId[id]),
  inspector: s.inspector,
  palette: s.palette,
  autoPage: s.autoPage,
  settings: s.settings,
});

describe("applyPatch", () => {
  it("rebuilds Go's view from the recorded patches", () => {
    let s: State | null = fromView(empty);
    for (const p of session.patches as unknown as Patch[]) {
      s = applyPatch(s!, p);
      expect(s).not.toBeNull();
    }
    expect(plain(s!)).toEqual(plain(fromView(session.view as unknown as View)));
  });

  it("splices an order", () => {
    let s = fromView(empty);
    const order = (value: unknown) => {
      s = applyPatch(s, { rev: s.rev + 1, ops: [{ op: "order", coll: "items", value }] } as Patch)!;
      return s.items.order;
    };
    const first = order(["a", "b", "c"]);
    expect(order({ at: 1, del: 1, ids: ["x", "y"] })).toEqual(["a", "x", "y", "c"]);
    expect(order({ at: 4, del: 0, ids: ["d"] })).toEqual(["a", "x", "y", "c", "d"]);
    expect(first).toEqual(["a", "b", "c"]);
    expect(order(null)).toEqual([]);
  });

  it("asks for the view again after a gap", () => {
    const s = fromView(empty);
    const p = (session.patches as unknown as Patch[])[1]!;
    expect(applyPatch(s, p)).toBeNull();
  });

  it("keeps the parts a patch leaves alone", () => {
    const patches = session.patches as unknown as Patch[];
    let s: State = fromView(empty);
    for (const p of patches.slice(0, -1)) s = applyPatch(s, p)!;
    const last = patches[patches.length - 1]!;
    const next = applyPatch(s, last)!;
    for (const coll of ["sessions", "projects", "items", "permissions", "changes", "automations"] as const) {
      if (!last.ops?.some((o) => o.coll === coll)) expect(next[coll]).toBe(s[coll]);
    }
  });

  it("keeps items.structureRev stable on streaming append ops", () => {
    let s = fromView({
      ...empty,
      items: [{ id: "m1", kind: "agent_message", text: "hello", streaming: true } as View["items"][number]],
    });
    const rev0 = s.items.structureRev;
    s = applyPatch(s, { rev: 1, ops: [{ op: "append", coll: "items", id: "m1", field: "text", value: " world" }] })!;
    expect(s.items.byId["m1"]?.text).toBe("hello world");
    expect(s.items.structureRev).toBe(rev0);

    // Upsert that adds a new item increments structureRev.
    s = applyPatch(s, {
      rev: 2,
      ops: [{ op: "upsert", coll: "items", id: "m2", value: { id: "m2", kind: "user_message", text: "next" } }],
    })!;
    expect(s.items.structureRev).toBe(rev0 + 1);
  });
});
