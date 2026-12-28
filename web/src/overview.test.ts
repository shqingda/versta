import { expect, test } from "vitest";
import { hasOverview } from "./components/Overview";
import type { Item } from "./mygo";

const state = (current: object | undefined, sent?: object, composer: object = {}) => ({
  current: current && { id: "s", ...current },
  composer,
  items: { order: sent ? ["u"] : [], byId: sent ? { u: { id: "u", kind: "user_message", ...sent } as Item } : {}, structureRev: 0 },
}) as unknown as Parameters<typeof hasOverview>[0];

test("the overview shows only with something to list", () => {
  expect(hasOverview(state(undefined))).toBe(false);
  expect(hasOverview(state({ project: "" }))).toBe(false);
  expect(hasOverview(state({ project: "" }, { text: "hi" }))).toBe(false);
  expect(hasOverview(state({ project: "shop" }))).toBe(true);
  expect(hasOverview(state({ project: "", jobs: [{ id: "j" }] }))).toBe(true);
  expect(hasOverview(state({ project: "" }, { files: ["a.txt"] }))).toBe(true);
  expect(hasOverview(state({ project: "" }, undefined, { attachments: [{ id: "a" }] }))).toBe(true);
});
