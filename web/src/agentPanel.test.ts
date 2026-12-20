import { expect, test } from "vitest";
import { parts, parsePanel } from "loomkit/core";
import source from "loomkit/prompt.txt?raw";
import embedded from "../../ogma/loomkit-prompt.txt?raw";

test("the embedded agent instructions and renderer use the same protocol", () => {
  expect(embedded).toBe(source);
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
