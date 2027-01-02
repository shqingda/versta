import { expect, test } from "vitest";
import { canClickRow, pressRow, rowsMoved } from "./components/sidebar/settling";

test("moved rows unlock on completion, including interrupted transitions", async () => {
  const before = new Map([["a", 0], ["b", 30], ["c", 60]]);
  const after = new Map([["b", 0], ["a", 30], ["c", 60], ["new", 90]]);
  const first = Promise.resolve();
  rowsMoved(before, after, first);
  expect(canClickRow("c", 60)).toBe(true);
  expect(canClickRow("new", 90)).toBe(false);
  let finish!: () => void;
  const second = new Promise<void>(done => { finish = done; });
  rowsMoved(after, before, second);
  await first;
  expect(canClickRow("b", 30)).toBe(false);
  pressRow("a", 0);
  finish();
  await second;
  expect(canClickRow("a", 0)).toBe(false);
  pressRow("a", 0);
  expect(canClickRow("a", 0)).toBe(true);
});

test("a click cannot cross targets even when transitions are off", () => {
  pressRow("a", 0);
  expect(canClickRow("b", 0)).toBe(false);
  pressRow("a", 0);
  expect(canClickRow("a", 30)).toBe(false);
  pressRow("a", 30);
  expect(canClickRow("a", 30)).toBe(true);
});
