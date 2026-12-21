import { expect, test } from "vitest";
import { choose, settled } from "./app/usePendingValue";

test("a local choice yields to any answer that is not an older value", () => {
  const confirm = <T,>(p: ReturnType<typeof choose<T>>) => ({ ...p, confirmed: true });
  const first = choose(undefined, 1, 2);
  // Before its call returns nothing ends the choice, whatever arrives.
  expect(settled(first, 2)).toBe(false);
  expect(settled(confirm(first), 1)).toBe(false); // the patch is still on its way
  expect(settled(confirm(first), 2)).toBe(true);
  expect(settled(confirm(first), 9)).toBe(true); // Go adjusted it, or another window won
  // A quick second choice is not undone by the first one's patch.
  const second = confirm(choose(first, 1, 3));
  expect(settled(second, 2)).toBe(false);
  expect(settled(second, 3)).toBe(true);
});
