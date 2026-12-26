import { expect, it } from "vitest";
import { soften } from "./app/PanelDivider";

it("a panel follows the hand within its bounds and ever less past them", () => {
  expect(soften(300, 200, 400)).toBe(300);
  const [a, b] = [soften(450, 200, 400) - 400, soften(500, 200, 400) - 400];
  expect(a).toBeGreaterThan(0);
  expect(a).toBeLessThan(50);
  expect(b - a).toBeLessThan(a);
  expect(200 - soften(150, 200, 400)).toBeCloseTo(a);
});
