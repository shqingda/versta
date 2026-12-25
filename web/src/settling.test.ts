import { expect, test } from "vitest";
import { rowsMoved, settling } from "./components/sidebar/settling";

test("only the rows that moved let clicks go by, for a moment", () => {
  rowsMoved(new Map([["a", 0], ["b", 30], ["c", 60]]), new Map([["b", 0], ["a", 30], ["c", 60], ["new", 90]]), 1000);
  expect(["a", "b", "c", "new"].filter(id => settling(id, 1100))).toEqual(["a", "b", "new"]);
  expect(settling("a", 1600)).toBe(false);
});
