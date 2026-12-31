import { expect, test } from "vitest";
import { itemAt } from "./state/stream";
import { parts } from "./loomkit/core";
import { computeWindow } from "./components/transcript/window";
import { applyPatch, fromView } from "./store";
import type { View } from "./mygo";
import session from "./testdata/session.json";

// Record distributions on the same machine, without flaky CI wall-clock gates.
test("long sessions retain scroll geometry and untouched rows during streaming", () => {
  const ids = Array.from({ length: 10000 }, (_, i) => "m" + i);
  const heights = new Map(ids.map((id, i) => [id, 36 + i % 127]));
  const total = [...heights.values()].reduce((a, b) => a + b, 0);
  const windowAt = (y: number) => computeWindow(ids, heights, y, 800);
  for (const y of [0, total / 2, total - 800]) {
    const w = windowAt(y);
    const visible = ids.slice(w.start, w.end).reduce((a, id) => a + heights.get(id)!, 0);
    expect(w.topPad + visible + w.bottomPad).toBe(total);
    expect(w.topPad).toBeLessThanOrEqual(y);
    expect(w.topPad + visible).toBeGreaterThanOrEqual(y + 800);
  }
  const initial = fromView({ ...session.view, items: ids.map(id => ({ id, kind: "agent_message", text: "" })) } as unknown as View);
  let state = initial;
  function append() {
    state = applyPatch(state, { rev: state.rev + 1, ops: [{ op: "append", coll: "items", id: "m9999", value: "x" }] })!;
  }
  append();
  expect(initial.items.byId.m9999.text).toBe("");
  expect(state.items.byId.m9999.text).toBe("x");
  expect(state.items.byId.m0).toBe(initial.items.byId.m0);
  expect(state.items.order).toBe(initial.items.order);
  const first = state;
  append();
  expect(itemAt(state.items, "m9999").text).toBe("xx");
  const other = applyPatch(state, { rev: state.rev + 1, ops: [
    { op: "append", coll: "items", id: "m0", value: "y" },
  ] })!;
  const mixed = applyPatch(other, { rev: other.rev + 1, ops: [
    { op: "append", coll: "items", id: "m9999", value: "z" },
    { op: "remove", coll: "items", id: "m1" },
  ] })!;
  expect(first.items.byId.m9999.text).toBe("x");
  expect(mixed.items.byId.m9999.text).toBe("xxz");
  expect(mixed.items.byId.m0.text).toBe("y");
  expect(mixed.items.byId.m1).toBeUndefined();
  expect(other.items.byId.m1).toBe(initial.items.byId.m1);
  expect(state.items.structureRev).toBe(initial.items.structureRev);
  if (!import.meta.env.VITE_VERSTA_BENCH) return;

  const reply = "Summary\n\n```loomkit\n" + JSON.stringify({ title: "Trip", blocks: [
    { type: "range", label: "Guests", max: 8 }, { type: "bars", labels: ["A","B"], values: [20,35] },
  ] }) + "\n```\n\n" + "More **text** here.\n\n".repeat(400);
  function measure(label: string, run: (i: number) => void) {
    const samples: number[] = [];
    for (let i = 0; i < 330; i++) {
      const start = performance.now();
      run(i);
      if (i >= 30) samples.push(performance.now() - start);
    }
    samples.sort((a, b) => a - b);
    console.log(label, "ms p50/p95/p99", [149, 284, 296].map(i => samples[i].toFixed(3)).join("/"));
  }
  measure("window 10k", i => windowAt(i * 7919 % (total - 800)));
  measure("append 10k", append);
  measure("append + 40 row reads", i => {
    append();
    for (let j = 0; j < 40; j++) itemAt(state.items, ids[(i + j) % ids.length]);
  });
  measure("panel + Markdown parse", i => parts(reply + i, true));
}, 20000);
