import { expect, test } from "vitest";
import { parts, parsePanel } from "./loomkit/core";
import embedded from "../../ogma/loomkit-prompt.txt?raw";
import appInstructions from "../../ogma/loomkit-app.txt?raw";
import { readFrame } from "./loomkit/appTree";
import { evaluateApp } from "./loomkit/appVmRuntime";
import { enqueue } from "./loomkit/appSession";

test("the app example in the assistant prompt produces a working stateful interaction", async () => {
  const example = appInstructions.split("\n")[1];
  const app = parsePanel(example)?.blocks[0];
  if (app?.type !== "app") throw Error("missing app block");
  const render = async (state: unknown, event: unknown) => readFrame(await evaluateApp({
    source: app.source, input: JSON.stringify({ state, event, inputs: {}, project: null }),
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
  const [intro, example] = embedded.split("\n");
  const fence = intro.match(/```[\w-]+/)?.[0];
  const panel = parsePanel(example);
  expect(panel).toBeDefined();
  expect(parts(fence + "\n" + example + "\n```")).toEqual(["", panel, ""]);
});

test("existing agent replies still hydrate", () => {
  const data = { title: "Old", blocks: [{ type: "text", text: "Body" }] };
  expect(parts("```versta-ui\n" + JSON.stringify(data) + "\n```")).toEqual(["", data, ""]);
});
