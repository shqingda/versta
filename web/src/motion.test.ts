import { expect, test } from "vitest";
import { springStep } from "../../packages/ui/src/motion";

test("spring follows elapsed time at both refresh rates and preserves velocity across reversals", () => {
  for (const hz of [60, 120]) {
    let position = 318, velocity = 0;
    for (let i = 0; i < hz; i++) {
      const next = springStep(position, velocity, 1 / hz);
      expect(next.position).toBeLessThan(position);
      expect(next.position).toBeGreaterThan(0);
      ({ position, velocity } = next);
    }
    expect(position).toBeCloseTo(springStep(318, 0, 1).position, 8);
  }
  for (const dt of [.08, .16, .24]) {
    const at = springStep(318, 0, dt);
    expect(springStep(at.position - 318, at.velocity, 0).velocity).toBeCloseTo(at.velocity);
    expect(springStep(at.position - 318, at.velocity, .6).position).toBeCloseTo(0, 1);
  }
});
