import { renderToStaticMarkup } from "react-dom/server";
import { expect, test, vi } from "vitest";
import { AppDrawing, isDrawing, type Drawing } from "./appDrawing";

const plot = {
  type: "drawing", width: 320, height: 120, label: "Build times",
  items: [
    { type: "line", x1: 10, y1: 100, x2: 310, y2: 100, stroke: "edge" },
    { type: "path", d: "M10 90 H25 V60 L40.5,30 70,44 Q80 70 100 40 C120 20 160 60 200 30", stroke: "accent" },
    { type: "rect", x: 10, y: 56, width: 52, height: 42, rx: 4, fill: "soft" },
    { type: "circle", cx: 200, cy: 30, r: 5, fill: "good" },
    { type: "text", x: 200, y: 18, text: "完成", size: 12, anchor: "middle" },
  ],
} satisfies Drawing;
const bar = { type: "rect", id: "fast", label: "Fast build", x: 8, y: 12, width: 90, height: 28, selected: true } as const;
const accept = (...items: unknown[]) => isDrawing({ ...plot, items });

test("bounded native geometry uses host colours, no generated HTML", () => {
  expect(isDrawing(plot)).toBe(true);
  const drawing: Drawing = { ...plot, items: [...plot.items,
    { type: "text", x: 10, y: 18, text: '</text><image href="foo"/>' },
  ] };
  const html = renderToStaticMarkup(<AppDrawing drawing={drawing} onSelect={vi.fn()} />);
  expect(html).toContain('role="img"');
  expect(html).toContain('viewBox="0 0 320 120"');
  expect(html).toContain('stroke="var(--tint)"');
  expect(html).toContain('fill="var(--green)"');
  expect(html).toContain("完成");
  expect(html).toContain("&lt;image");
  expect(html).not.toMatch(/<image|tabindex=/i);
});

test("named actions share one initial tab stop on the selected shape and remain local", () => {
  const drawing: Drawing = { ...plot, items: [
    { ...bar, id: "slow", label: "Slow build", y: 58, selected: false }, bar, ...plot.items,
  ] };
  const onSelect = vi.fn();
  expect(isDrawing(drawing)).toBe(true);
  const html = renderToStaticMarkup(<AppDrawing drawing={drawing} onSelect={onSelect} />);
  expect(html).toContain('role="group"');
  expect(html.match(/role="button"/g)).toHaveLength(2);
  expect(html.match(/tabindex="0"/gi)).toHaveLength(1);
  expect(html).toMatch(/tabindex="0" aria-label="Fast build" aria-pressed="true"/i);
  expect(html).toContain("<title>Slow build</title>");
  expect(html).toContain('pointer-events="none"');
  expect(html).not.toMatch(/ id=| onclick=/i);
  expect(onSelect).not.toHaveBeenCalled();
});

test("rejects active content, external paints, foreign keys and spoofed or ambiguous actions", () => {
  for (const bad of [
    { type: "foreignObject" }, { type: "image" }, { href: "https://example.test/" },
    { style: "position:fixed" }, { onClick: "x" }, { fill: "url(#target)" },
    { stroke: "var(--accent)" }, { fill: "__proto__" }, { stroke: "constructor" },
    { fill: "none", stroke: "none" }, { id: "9bad" }, { id: "a b" }, { id: undefined },
    { label: "" }, { label: "x\u202e" }, { selected: "true" }, { children: [] },
  ]) expect(accept({ ...bar, ...bad })).toBe(false);
  expect(isDrawing({ ...plot, dangerouslySetInnerHTML: {} })).toBe(false);
  expect(accept(bar, bar)).toBe(false);
  expect(accept(Object.create(bar))).toBe(false);
  expect(accept(...Array.from({ length: 33 }, (_, i) => ({ ...bar, id: "s" + i })))).toBe(false);
});

test("validates path grammar, canvas dimensions, geometry bounds and total complexity", () => {
  const path = (d: string) => ({ type: "path", d });
  expect(accept(path("M1,2L3,4 20,30Z"))).toBe(true);
  for (const bad of ["", "M1 2", "L1 2", "M0 0l2 3", "M0 0L2 1.1.4", "M0 0 H321", "M0 0 V121",
    "M0 0Q10,10", "M0 0C1 2 3 4 5 121", "M2 2Z1", "M2,2L3,,4", "M0 0L1e5 -1",
    "M1 1" + "L1 1".repeat(128), "M0 0L1 1" + " ".repeat(2048),
  ]) expect(accept(path(bad))).toBe(false);
  const full = path("M1 1" + "L1 1".repeat(127));
  expect(accept(...Array(8).fill(full))).toBe(true);
  expect(accept(...Array(9).fill(full))).toBe(false);
  expect(accept(...Array(129).fill(plot.items[0]))).toBe(false);
  for (const bad of [{ width: 1201 }, { height: -1 }, { width: 50.1 }, { items: [] }, { items: [null] }])
    expect(isDrawing({ ...plot, ...bad })).toBe(false);
  for (const bad of [{ x: Infinity }, { y: NaN }, { width: 313 }, { strokeWidth: 12 }, { rx: 20 }])
    expect(accept({ ...bar, ...bad })).toBe(false);
  expect(accept({ type: "circle", cx: 2, cy: 10, r: 3 })).toBe(false);
  expect(accept({ type: "text", x: 0, y: 50, size: 150, text: "A" })).toBe(false);
});
