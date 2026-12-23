import { expect, test, vi } from "vitest";
import { draftWrites } from "./components/dock/draftWrites";
test("coalesces while waiting for confirmation and clears a sent draft", async () => {
  let finish!: (value: string) => void;
  const write = vi.fn(() => new Promise<string>(resolve => { finish = resolve; }));
  const q = draftWrites(write, vi.fn());
  q.open("a", "old", ""); q.save("a", "1"); q.save("a", "12"); q.save("a", "");
  expect(write).toHaveBeenCalledTimes(1);
  finish("one"); await Promise.resolve();
  expect(write).toHaveBeenLastCalledWith("a", "", "one");
});
test("reconnect uses original base; conflict preserves local copy without retry", async () => {
  const failed = vi.fn();
  const write = vi.fn().mockRejectedValue(new Error("draft_conflict"));
  const q = draftWrites(write, failed);
  q.ready(false); q.open("a", "old", ""); q.save("a", "local");
  expect(q.open("a", "changed", "other")).toBe("local");
  q.ready(true); await Promise.resolve();
  expect(write).toHaveBeenCalledWith("a", "local", "old");
  expect(failed).toHaveBeenCalledWith("a", "local", expect.any(Error));
});
