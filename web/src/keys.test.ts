import { describe, expect, it } from "vitest";
import { composing } from "./keys";

describe("WebKit input method key ownership", () => {
  it("keeps Return and Escape with the input method during composition", () => {
    for (const keyCode of [13, 27]) {
      expect(composing({ isComposing: true, keyCode })).toBe(true);
      expect(composing({ isComposing: false, keyCode })).toBe(false);
    }
  });

  it("ignores the final key even when WebKit has already ended composition", () => {
    expect(composing({ isComposing: false, keyCode: 229 })).toBe(true);
  });
});
