import { expect, test } from "vitest";
import { parts } from "./loomkit/core";
import embedded from "../../ogma/loomkit-prompt.txt?raw";
import appInstructions from "../../ogma/loomkit-app.txt?raw";
import { readFrame } from "./loomkit/appTree";
import { evaluateApp } from "./loomkit/appVmRuntime";
import { enqueue } from "./loomkit/appSession";

test("the assistant examples work as individual replies for an app and a native summary", async () => {
  const [example, summary] = [...appInstructions.matchAll(/^```loomkit\n[\s\S]*?^```$/gm)]
    .map(([reply]) => parts(reply)[1]);
  expect(summary).toMatchObject({ blocks: [{ type: "app", v: 1, project: true }] });
  if (!example || typeof example === "string") throw Error("missing fenced app example");
  const app = example.blocks[0];
  if (app?.type !== "app" || !app.source) throw Error("missing app block");
  const source = app.source;
  const render = async (state: unknown, event: unknown) => readFrame(await evaluateApp({
    source, input: JSON.stringify({ state, event, inputs: {}, project: null }),
  }));
  const first = await render({}, { type: "init" });
  expect(first?.draft).toBe("Count 0");
  expect((await render(first?.state, { type: "click", id: "add" }))?.draft).toBe("Count 1");
  expect(readFrame(JSON.stringify({ view: [{ type: "ask", label: "Send", text: "draft" }] }))).toBeUndefined();
});

test("typing is coalesced without losing edits across a click", () => {
  const edit = (value: string) => ({ type: "change", id: "name", value } as const);
  const click = { type: "click", id: "save" } as const;
  const typed = enqueue([edit("a")], edit("ab"));
  expect(enqueue(enqueue(typed, click), edit("abc"))).toEqual([edit("ab"), click, edit("abc")]);
});

test("the embedded agent instructions and renderer use the same protocol", () => {
  const panel = parts(embedded)[1];
  expect(panel).toMatchObject({ blocks: [{ type: "range" }, { type: "metrics" }, { type: "callout" }] });
});

test("existing agent replies still hydrate", () => {
  const data = { title: "Old", blocks: [{ type: "text", text: "Body" }] };
  expect(parts("```versta-ui\n" + JSON.stringify(data) + "\n```")).toEqual(["", data, ""]);
});
