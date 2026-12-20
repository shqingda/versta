import { expect, test, vi } from "vitest";
import type { Patch, View } from "./mygo";
import { getState, start } from "./store";

const bridge = vi.hoisted(() => ({ snapshot: vi.fn(), on: vi.fn() }));
vi.mock("mygo-runtime", () => ({ isMyGo: () => true }));
vi.mock("./mygo", () => ({ Versta: bridge, events: { view: bridge } }));

test("startup gap, repeated gaps, stale snapshot and retry converge without losing appends", async () => {
  vi.useFakeTimers();
  const view = (rev: number) => ({ rev, items: [{ id: "a", text: String(rev) }] } as unknown as View);
  const patch = (rev: number): Patch => ({ rev, ops: [{ op: "append", coll: "items", id: "a", value: String(rev) }] });
  bridge.snapshot.mockResolvedValueOnce(view(1)).mockResolvedValueOnce(view(2));
  const ready = start();
  const push = bridge.on.mock.calls[0][0];
  push(patch(4));
  push(patch(3));
  await ready;
  await vi.advanceTimersByTimeAsync(1000);
  expect(getState()?.items.byId.a.text).toBe("234");
  bridge.snapshot.mockResolvedValueOnce(view(3)).mockRejectedValueOnce(Error("offline")).mockResolvedValueOnce(view(6));
  push(patch(8));
  push(patch(7));
  push(patch(7));
  expect(bridge.snapshot).toHaveBeenCalledTimes(3);
  await vi.advanceTimersByTimeAsync(0);
  expect(getState()?.rev).toBe(4);
  await vi.advanceTimersByTimeAsync(5000);
  expect(getState()?.items.byId.a.text).toBe("678");
  vi.useRealTimers();
});
