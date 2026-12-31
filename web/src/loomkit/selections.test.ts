import { afterEach, expect, test, vi } from "vitest";
import { loadChoices, saveChoices } from "./selections";

afterEach(() => { vi.unstubAllGlobals(); });
const id = "abc1".repeat(8) + ":";
test("restore bounded numeric panel choices only for a matching revision and position", () => {
  const cache = new Map<string, string>();
  vi.stubGlobal("localStorage", { getItem: cache.get.bind(cache), setItem: cache.set.bind(cache), removeItem: cache.delete.bind(cache) });
  const values = { "#workers": 4, "tabs:2": 1, "3/0": 1 };
  saveChoices(id + 1, { ...values, command: 1, "tabs:3": -1, "#nan": NaN, "range:0": 0, "#overflow": 1e20 });
  expect(loadChoices(id + 1)).toEqual(values);
  expect(loadChoices(id + 2)).toEqual({});
  expect(loadChoices("1".repeat(32) + ":1")).toEqual({});
  for (let i = 2; i <= 257; ++i) saveChoices(id + i, values);
  expect(cache.size).toBe(257);
  expect(loadChoices(id + 1)).toEqual({});
  expect(loadChoices(id + 257)).toEqual(values);
});

test("corrupt or unavailable storage cannot break a reply", () => {
  vi.stubGlobal("localStorage", { getItem: () => "{", setItem: () => { throw Error(); } });
  saveChoices(id + 1, { "#workers": 4 });
  expect(loadChoices(id + 1)).toEqual({});
});
