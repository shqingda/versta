import { renderToStaticMarkup } from "react-dom/server";
import { expect, test } from "vitest";
import { LoomKit, Metrics, PanelView, say, type Panel } from "./index";
import { readFrame } from "./appTree";
import { columnsFor, ems } from "./Fit";
import { PanelSelections, type Selections } from "./selectionContext";

test("computed app metrics mix numbers and literal statuses without re-evaluating text", () => {
  const metric = readFrame(JSON.stringify({ view: [{ type: "metrics", items: [
    { label: "Memory", value: 416, unit: "MB" },
    { label: "Status", value: "Over budget" },
    { label: "Branch", value: "release/2+1" },
  ] }] }))?.view[0];
  if (metric?.type !== "metrics") throw Error("missing app metrics");
  const html = renderToStaticMarkup(<Metrics items={metric.items} />);
  expect(html).toContain("416");
  expect(html).toContain("Over budget");
  expect(html).toContain("release/2+1");
});

test("remounts reuse only this message's valid selections, with independent panels", () => {
  const memory: Selections = new Map([["m1", new Map([
    ["1:Estimate", { values: { "#workers": 4 } }], ["3:Estimate", { values: { "#workers": 6 } }],
  ])]]);
  const panel = (max: number) => "```loomkit\n" + JSON.stringify({
    title: "Estimate", blocks: [{ type: "range", id: "workers", label: "Workers", min: 1, max },
      { type: "metrics", items: [{ label: "Memory", value: "workers*64" }] },
      { type: "callout", tone: "warn", when: "workers*64>256", text: "Over budget" }],
  }) + "\n```";
  const render = (id: string, max = 8) => renderToStaticMarkup(<PanelSelections.Provider value={memory}>
    <LoomKit messageId={id} content={panel(max) + "\n\n" + panel(max)} />
  </PanelSelections.Provider>);
  expect(render("m1")).toMatch(/<dd>256<\/dd>.*<dd>384<\/dd>/s);
  expect(render("m1").match(/Over budget/g)).toHaveLength(1);
  expect(render("m1", 5)).not.toContain("Over budget");
  expect(render("m1", 5)).toMatch(/<dd>256<\/dd>.*<dd>64<\/dd>/s);
  expect(render("m2").match(/<dd>64<\/dd>/g)).toHaveLength(2);
});

test("draft actions require a closed and validated panel", () => {
  const panel = { title: "Compare", blocks: [{ type: "ask", label: "Follow up", text: "Explain" }] };
  const source = "```loomkit\n" + JSON.stringify(panel);
  const render = (suffix: string) => renderToStaticMarkup(<LoomKit content={source + suffix} streaming onAsk={() => {}} />);
  expect(render("")).not.toContain("<button");
  expect(render("bad\n```")).not.toContain("<button");
  expect(render("\n```")).toContain(">Follow up</button>");
});

test("model strings remain text and inactive panels are not mounted", () => {
  const out = renderToStaticMarkup(<PanelView panel={{ title: "<script>", blocks: [
    { type: "tabs", labels: ["First", "Second"], panels: [
      [{ type: "bars", labels: ["<img src=x>"], values: [30] }],
      [{ type: "text", text: "Hidden" }],
    ] },
  ] }} />);
  expect(out).toContain("&lt;script&gt;");
  expect(out).toContain("&lt;img src=x&gt;");
  expect(out).not.toContain("Hidden");
});

test("renders mixed content with an optional host action and safe pending state", () => {
  const prefix = "Intro\n\n```loomkit\n" + JSON.stringify({ title: "Trip", blocks: [{ type: "range", label: "People", max: 4 }] });
  expect(renderToStaticMarkup(<LoomKit content={prefix.slice(0, 60)} streaming />)).toContain("Loading");
  // Nothing is handed on from a panel still being written.
  const partial = renderToStaticMarkup(<LoomKit content={prefix} streaming onAction={() => {}} />);
  expect(partial).toContain("People");
  expect(partial).not.toContain("Use selection");
  const content = prefix + "\n```\n\nEnd";
  const out = renderToStaticMarkup(<LoomKit content={content} onAction={() => {}} />);
  expect(out).toMatch(/Intro.*Trip.*People.*Use selection.*End/s);
  expect(renderToStaticMarkup(<LoomKit content={content} />)).not.toContain("Use selection");
});

test("inputs feed the arithmetic, and a question needs a host to take it", () => {
  const panel: Panel = { title: "T", blocks: [
    { type: "range", id: "people", label: "People", min: 1, max: 10, value: 3 },
    { type: "choice", id: "fare", label: "Seat", options: [{ label: "A", value: 100 }, { label: "B", value: 200 }], value: 200 },
    { type: "toggle", id: "tax", label: "Tax", value: true },
    { type: "metrics", items: [{ label: "Total", value: "people*fare*(1+tax/10)", unit: "$" }, { label: "None", value: "1/0" }] },
    { type: "bars", labels: ["Up", "Down"], values: ["people", -1], unit: "%" },
    { type: "line", x: { from: 0, to: 2 }, series: [{ name: "One", y: "x*people" }, { name: "Two", y: "x" }] },
    { type: "ask", label: "More", text: "Tell me more" },
  ] };
  const out = renderToStaticMarkup(<PanelView panel={panel} />);
  expect(out).toContain("$660");
  expect(out).toContain("<dd>–</dd>");
  expect(out).toContain("−1%");
  expect(out).not.toContain("NaN");
  expect(out).not.toContain("More");
  expect(renderToStaticMarkup(<PanelView panel={panel} onAsk={() => {}} />)).toContain("More");
});

test("numbers read as people write them", () => {
  expect([say(1234.5, "¥"), say(-3, "$"), say(12.345, "kg"), say(0.12345), say(5, "元"), say(NaN, "%"), say(-0.00001)])
    .toEqual(["¥1,235", "−$3", "12.35\u00a0kg", "0.1235", "5元", "–", "0"]);
});

test("a row takes the columns that fit without leaving the last one empty", () => {
  expect(columnsFor(8, 1)).toBe(1);
  expect(columnsFor(8, 2)).toBe(2);
  expect(columnsFor(8, 5)).toBe(4);
  expect(columnsFor(5, 4)).toBe(3);
  expect(columnsFor(3, 2)).toBe(2);
  expect(columnsFor(2, 6)).toBe(2);
  expect(ems("月房租")).toBeGreaterThan(ems("abc"));
});

test("inputs in a row are laid out together, and apart from what follows", () => {
  const range = (id: string) => ({ type: "range" as const, id, label: id, max: 9 });
  const panel: Panel = { title: "T", blocks: [range("a"), range("b"), { type: "text", text: "between" }, range("c"),
    { type: "ask", label: "One", text: "1" }, { type: "ask", label: "Two", text: "2" }] };
  const out = renderToStaticMarkup(<PanelView panel={panel} onAsk={() => {}} />);
  expect(out.match(/loom-fields/g)).toHaveLength(2);
  expect(out.match(/loom-asks/g)).toHaveLength(1);
  expect(renderToStaticMarkup(<PanelView panel={panel} />)).not.toContain("loom-asks");
});
