import { afterEach, expect, test, vi } from "vitest";
import page from "../index.html?raw";

afterEach(() => { vi.useRealTimers(); });

test.each([0, 120, 149, 150, 151, 180, 500, 2000])("one boot clock at %i ms", ms => {
  vi.useFakeTimers();
  const root = { dataset: {} as Record<string, string>, style: { setProperty: vi.fn() } };
  const script = page.match(/<script>([\s\S]*?)<\/script>/)![1];
  const storage = new Map([["windowTheme", "dark"], ["windowZoom", "1.1"], ["sidebar", "flush"]]);
  const run = new Function("document", "location", "localStorage", script);
  run({ documentElement: root, createElement: () => ({ getContext: () => null }) }, { search: "?window=settings" }, { getItem: (key: string) => storage.get(key) });
  expect(root.dataset).toMatchObject({ boot: "waiting", theme: "dark", sidebar: "flush", window: "settings" });
  vi.advanceTimersByTime(ms);
  expect(root.dataset.boot).toBe(ms < 150 ? "waiting" : "visible");
  delete root.dataset.boot;
  vi.advanceTimersByTime(3000);
  expect(root.dataset.boot).toBeUndefined();
});

// Nothing kept is a new install; an empty choice is one made, or left, before.
test.each([
  [{}, "flush", "tinted"],
  [{ sidebar: "" }, undefined, undefined],
  [{ sidebar: "flush" }, "flush", undefined],
  [{ sidebar: "", glass: "tinted" }, undefined, "tinted"],
  [{ sidebar: "flush", glass: "" }, "flush", undefined],
])("first look with %o", (kept, sidebar, glass) => {
  vi.useFakeTimers();
  const root = { dataset: {} as Record<string, string>, style: { setProperty: vi.fn() } };
  const run = new Function("document", "location", "localStorage", page.match(/<script>([\s\S]*?)<\/script>/)![1]);
  run({ documentElement: root, createElement: () => ({ getContext: () => null }) }, { search: "" }, { getItem: (key: string) => (kept as Record<string, string>)[key] ?? null });
  expect(root.dataset.sidebar).toBe(sidebar);
  expect(root.dataset.glass).toBe(glass);
});
