import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, expect, test, vi } from "vitest";
import embedded from "../../../ogma/loomkit-tools.txt?raw";
import { displayBlocks, parsePanel, parts } from "./core";
import { LoomKit } from "./LoomKit";
import { launch } from "./ToolView";
import { execute } from "./execute";
import { limits, references, requestFor, type Tool } from "./tool";

const workers = vi.hoisted(() => [] as {
  terminate: ReturnType<typeof vi.fn>;
  postMessage: ReturnType<typeof vi.fn>;
  onmessage: (event: { data: unknown }) => void;
}[]);
vi.mock("./tool.worker?worker&inline", () => ({
  default: class {
    terminate = vi.fn();
    postMessage = vi.fn();
    onmessage = () => {};
    constructor() { workers.push(this); }
  },
}));

const example = parts(embedded)[1];
if (!example || typeof example === "string" || example.blocks[1]?.type !== "tool")
  throw Error("missing fenced tool example");
const tool: Tool = example.blocks[1];
const request = requestFor(tool, { budget: 352 })!;
const run = (tool: Tool) => displayBlocks(execute(requestFor(tool, {})!));
const panel = (tool: unknown) => JSON.stringify({ ...example, blocks: [example.blocks[0], tool] });

afterEach(() => {
  vi.useRealTimers();
  workers.length = 0;
});

test("only named numeric inputs reach the worker; the example recomputes and switches outputs", () => {
  expect(JSON.parse(requestFor(tool, { budget: 352, unrelated: 99 })!).values).toEqual({ budget: 352 });
  expect(displayBlocks(execute(request))).toEqual([{ type: "metrics", items: [
    { label: "Workers", value: 4 }, { label: "Memory", value: 352, unit: "MB" },
  ] }]);
  expect(displayBlocks(execute(requestFor(tool, { budget: 160 })!))?.at(-1)).toMatchObject({ type: "text" });
  expect(requestFor(tool, {})).toBeUndefined();
  expect(requestFor(tool, { budget: Infinity })).toBeUndefined();
  expect(execute(JSON.stringify({ ...JSON.parse(request), extra: "secret" }))).toBeNull();
});

test("custom formulas build multiple local views over the same derived data", () => {
  const result = run({ type: "tool", v: 1, steps: [
    { id: "scale", value: "2*3" },
    { id: "samples", over: [0, 1, 2, 4], where: "x>0", map: "x" },
    { id: "cost", over: "samples", map: "x*scale" },
    { id: "total", over: "cost", initial: 0, reduce: "acc+x" },
  ], outputs: [
    { type: "table", columns: [{ label: "N", values: "samples" }, { label: "Cost", values: "cost" }] },
    { type: "line", name: "Cost", values: "cost" },
    { type: "bars", labels: ["A", "B", "C"], values: "cost" },
    { type: "metrics", items: [{ label: "Total", value: "total" }] },
    { type: "text", when: "total>100", text: "Above budget" },
  ] });
  expect(result).toMatchObject([
    { type: "table", rows: [["N", "Cost"], ["1", "6"], ["2", "12"], ["4", "24"]] },
    { type: "line", series: [{ name: "Cost", values: [6, 12, 24] }] },
    { type: "bars", values: [6, 12, 24] },
    { type: "metrics", items: [{ label: "Total", value: 42 }] },
  ]);
});

test("streaming and historical replies do not run instructions; actions require a complete fence", () => {
  const source = "```loomkit\n" + panel(tool);
  const render = (suffix: string, streaming: boolean) =>
    renderToStaticMarkup(<LoomKit content={source + suffix} streaming={streaming} />);
  expect(render("", true)).not.toContain("Run estimate");
  expect(render("\n```", false)).toContain("Run estimate");
  expect(workers).toHaveLength(0);
  expect(parts(source, false)).toEqual([source]);
});

test("rejects capabilities, invalid inputs, loops and recursive tool output before running", () => {
  for (const invalid of [
    { ...tool, v: 2 }, { ...tool, script: "alert(1)" },
    { ...tool, steps: [{ id: "n", value: "fetch(1)" }] },
    { ...tool, steps: [{ id: "n", value: "n+1" }] },
    { ...tool, steps: [{ id: "a", value: "b" }, { id: "b", value: "a" }] },
    { ...tool, steps: [{ id: "__proto__", value: "1" }] },
    { ...tool, steps: [{ id: "n", over: 101, map: "x" }] },
    { ...tool, outputs: [{ type: "ask", label: "Run", text: "send" }] },
    { ...tool, outputs: [tool] },
    { ...tool, outputs: [{ type: "metrics", items: [{ label: "X", value: "missing" }] }] },
  ]) expect(parsePanel(panel(invalid))).toBeUndefined();
  for (const data of [
    [tool], [{ type: "ask", label: "A", text: "B" }],
    [{ type: "metrics", items: [{ label: "x", value: "2+2" }] }],
    [{ type: "line", x: { from: 0, to: 1 }, series: [{ name: "X", y: "x" }] }],
  ]) expect(displayBlocks(JSON.stringify(data))).toBeNull();
});

test("caps bytes, numeric arena, instruction count and non-finite values", () => {
  expect(execute("字".repeat(6000))).toBeNull();
  expect(displayBlocks(" ".repeat(limits.output) + "[]")).toBeNull();
  const outputs: Tool["outputs"] = [{ type: "text", text: "Done" }];
  const make = (steps: Tool["steps"]): Tool => ({ type: "tool", v: 1, steps, outputs });
  const storage = make(Array.from({ length: 11 }, (_, i) => ({ id: "s" + i, over: 100, map: "x" })));
  const busy = make(Array.from({ length: 24 }, (_, i) => ({ id: "v" + i, over: 100, map: "x", where: "x<=2" })));
  expect(references(storage)).toEqual([]);
  expect(run(storage)).toBeNull();
  expect(run(make([{ id: "n", value: "1/0" }]))).toBeNull();
  expect(references(busy)).toEqual([]);
  expect(run(busy)).toBeNull();
  const wide: Tool = {
    type: "tool", v: 1, steps: [{ id: "many", over: 59, map: "1000000000000" }],
    outputs: Array.from({ length: 8 }, () => ({
      type: "table", columns: Array.from({ length: 8 }, () => ({ label: "N", values: "many" })),
    })),
  };
  expect(references(wide)).toEqual([]);
  expect(run(wide)).toBeNull();
});

test("changing inputs cancels stale replies; timeout and invalid worker output always terminate", () => {
  vi.useFakeTimers();
  const result = vi.fn();
  const cancel = launch(request, result);
  expect(workers[0].postMessage).toHaveBeenCalledWith(request);
  cancel!();
  workers[0].onmessage({ data: execute(request) });
  expect(result).not.toHaveBeenCalled();
  launch(request, result);
  vi.advanceTimersByTime(limits.ms);
  expect(result).toHaveBeenLastCalledWith(null);
  launch(request, result);
  workers[2].onmessage({ data: JSON.stringify([tool]) });
  expect(result).toHaveBeenLastCalledWith(null);
  launch(request, result);
  workers[3].onmessage({ data: execute(request) });
  expect(result).toHaveBeenLastCalledWith(displayBlocks(execute(request)));
  expect(result).toHaveBeenCalledTimes(3);
  for (const worker of workers) expect(worker.terminate).toHaveBeenCalledTimes(1);
});
