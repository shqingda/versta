import { expect, test } from "vitest";
import { lapFrames } from "./components/dock/edgeLap";

test("the light goes once round the box at an even speed", () => {
  const w = 600, h = 90, r = 20;
  const frames = lapFrames(w, h, r).map(({ offset, transform }) => {
    const [x, y, turn] = transform.match(/-?[\d.]+/g)!.map(Number) as [number, number, number];
    return { offset, x, y, turn };
  });
  const total = 2 * (w + h - 4 * r) + 2 * Math.PI * r;
  expect(frames[0]).toEqual({ offset: 0, x: r, y: 0, turn: 0 });
  expect(frames.at(-1)).toEqual({ offset: 1, x: r, y: 0, turn: 360 });
  for (let i = 1; i < frames.length; i++) {
    const a = frames[i - 1]!, b = frames[i]!;
    expect(b.x >= 0 && b.x <= w && b.y >= 0 && b.y <= h).toBe(true);
    expect(Math.hypot(b.x - a.x, b.y - a.y) / total).toBeCloseTo(b.offset - a.offset, 3);
  }
  expect(lapFrames(0, 0, 0)).toEqual([]);
});
