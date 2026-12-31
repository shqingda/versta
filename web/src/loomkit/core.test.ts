import { expect, test } from "vitest";
import { compile, parts, parsePanel, parsePartial, scaled, ticks, value } from "./core";

const bars = { type: "bars", labels: ["A", "B"], values: [0.1, 12] };
const panel = { title: "Cost", blocks: [
  { type: "range", label: "Guests", max: 5 },
  { type: "tabs", labels: ["A", "B"], panels: [[bars], [{ type: "text", text: "Unavailable" }]] },
] };
const fence = "```versta-ui\n" + JSON.stringify(panel) + "\n```";

test("only completed panels activate, preserving adjacent Markdown", () => {
  expect(parts(fence.slice(0, -1))).toEqual([fence.slice(0, -1)]);
  expect(parts("Intro\n\n" + fence + "\n\nMore")).toEqual(["Intro\n\n", panel, "\n\nMore"]);
  expect(parts(fence + "\n\n" + fence)).toEqual(["", panel, "\n\n", panel, ""]);
  expect(scaled(bars.values, 3)).toEqual([0.3, 36]);
});

test("invalid and nested code stays copyable", () => {
  for (const source of ["````md\n" + fence + "\n````", fence.replace("range", "script"), fence.replace("5", "-5")]) {
    expect(parts(source)).toEqual([source]);
  }
  for (const block of [{ ...bars, values: [1] }, { type: "table", rows: [["A"], ["B", "C"]] },
    { type: "tabs", labels: ["x"], panels: [panel.blocks] }, { type: "text", text: "x".repeat(501) }]) {
    expect(parsePanel(JSON.stringify({ title: "X", blocks: [block] }))).toBeUndefined();
  }
});

test("streaming shows finished blocks and restores interrupted content", () => {
  const open = fence.slice(0, -3);
  expect(parts("```versta-ui\n{\"title\":\"Cost\",\"blocks\":[{\"type\"", true)).toEqual(["", null]);
  expect(parts(open, true)).toEqual(["", { ...panel, partial: true }]);
  expect(parts(open, false)).toEqual([open]);
  expect(parts(fence + "\n\n" + open, true)).toEqual(["", panel, "\n\n", { ...panel, partial: true }]);
  expect(parts(fence, true)).toEqual(["", panel, ""]);
  const malformed = "```loomkit\n" + "[".repeat(6000) + "{}".repeat(6000);
  expect(parts(malformed, true)).toEqual(["", null]);
  expect(parts(malformed, false)).toEqual([malformed]);
});

test("a panel being written only grows, whatever the cut", () => {
  const whole = { title: "Trip }]\" {[", blocks: [
    { type: "range", id: "n", label: "People", max: 9, value: 2 },
    { type: "metrics", items: [{ label: "A", value: "n*2" }, { label: "B", value: "later+1" }] },
    { type: "tabs", labels: ["x", "y"], panels: [[{ type: "text", text: "}" }], [{ type: "number", id: "later", label: "L" }]] },
    { type: "table", rows: [["a", "b"], ["1", "2"]] },
  ] };
  const source = JSON.stringify(whole);
  expect(parsePanel(source)).toEqual(whole);
  let before = 0;
  for (let i = 0; i <= source.length; i++) {
    const seen = parsePartial(source.slice(0, i))?.blocks ?? [];
    expect(seen.length).toBeGreaterThanOrEqual(before);
    seen.slice(0, -1).forEach((b, j) => expect(b).toEqual(whole.blocks[j]));
    before = seen.length;
  }
  expect(before).toBe(4);
});

test("arithmetic", () => {
  const vars = { a: 3, b: 4, yes: 1 };
  for (const [source, want] of [["1+2*3", 7], ["(1+2)*3", 9], ["-a+b", 1], ["10-3-2", 5], ["8/2/2", 2], ["7%4", 3], ["a<b", 1], ["a==b", 0], ["1+1>=2", 1],
    ["if(yes, a, b)", 3], ["max(a, b, 9)", 9], ["round(a/b, 1)", 0.8], ["round(1.005*1000)", 1005], ["pow(a, 2) + sqrt(b)", 11], ["0.1+0.2", 0.3], [".5*a", 1.5]] as const)
    expect(value(source, vars), source).toBe(want);
  for (const source of ["a/0", "missing", "sqrt(-1)"]) expect(value(source, vars), source).toBeNaN();
  for (const source of ["", "1+", "a b", "alert(1)", "constructor(1)", "a.b", "a[0]", "min()", "if(1,2)", "a=1", "`x`", "'x'", "1;2", "(".repeat(30) + "1" + ")".repeat(30), "1+".repeat(200) + "1"])
    expect(compile(source), source).toBeUndefined();
  for (const name of ["constructor", "__proto__", "toString"]) expect(value(name, {})).toBeNaN();
});

test("panels name what their arithmetic asks for", () => {
  const input = { type: "number", id: "n", label: "N" };
  const metric = (value: unknown) => ({ type: "metrics", items: [{ label: "A", value }] });
  const ok = (...blocks: unknown[]) => !!parsePanel(JSON.stringify({ title: "X", blocks }));
  expect(ok(input, metric("n+1"))).toBe(true);
  expect(ok({ type: "columns", columns: [[metric("n+1")], [input]] })).toBe(true);
  expect(ok(metric("n+1"))).toBe(false);
  expect(ok(input, input)).toBe(false);
  expect(ok(input, metric("x"))).toBe(false);
  for (const id of ["min", "x", "__proto__", "constructor", "toString", "1a", "a-b", ""]) expect(ok({ ...input, id })).toBe(false);
  expect(ok({ ...input, min: 5, max: 1 })).toBe(false);
  expect(ok({ ...input, max: 1, value: 2 })).toBe(false);
  expect(ok({ ...input, step: 0 })).toBe(false);
  expect(ok({ type: "line", labels: ["a", "b"], series: [{ name: "S", values: [1, -2] }] })).toBe(true);
  expect(ok({ type: "line", labels: ["a", "b"], series: [{ name: "S", values: [1] }] })).toBe(false);
  expect(ok(input, { type: "line", x: { from: 0, to: 9 }, series: [{ name: "S", y: "n*x" }] })).toBe(true);
  expect(ok({ type: "line", series: [{ name: "S", y: "x" }] })).toBe(false);
  expect(ok({ type: "bars", labels: ["a"], values: [-3], unit: "%" })).toBe(true);
  expect(ok({ type: "columns", columns: [[{ type: "tabs", labels: ["a"], panels: [[input]] }]] })).toBe(false);
});

test("ticks are round and cover the values", () => {
  expect(ticks(0, 97)).toEqual([0, 50, 100]);
  expect(ticks(-30, 60)).toEqual([-50, 0, 50, 100]);
  expect(ticks(0, 0)).toEqual([0, 0.5, 1]);
  for (const [low, high] of [[0, 0.003], [-7, 1e9], [5, 5], [-4, -4]]) {
    const t = ticks(low, high);
    expect(t.length).toBeLessThan(8);
    expect(t[0]).toBeLessThanOrEqual(low);
    expect(t.at(-1)).toBeGreaterThanOrEqual(high);
  }
});
