import { expect, test } from "vitest";
import { recall } from "./components/dock/recall";

const sent = ["one", "two\nlines", "three"];

test("walks back through what was sent and forward to an empty box", () => {
  let r = recall(sent, null, "", true, 0)!;
  expect(r).toEqual({ at: 2, text: "three" });
  r = recall(sent, r, r.text, true, 5)!;
  expect(r.text).toBe("two\nlines");
  expect(recall(sent, r, r.text, true, 9)).toBeNull(); // the cursor goes up a line first
  r = recall(sent, r, r.text, true, 2)!;
  expect(r.text).toBe("one");
  expect(recall(sent, r, r.text, true, 0)).toBeNull();
  r = recall(sent, { at: 2, text: "three" }, "three", false, 5)!;
  expect(r).toEqual({ at: 3, text: "" });
});

test("leaves what is being written alone", () => {
  expect(recall(sent, null, "draft", true, 0)).toBeNull();
  expect(recall(sent, { at: 2, text: "three" }, "three!", true, 0)).toBeNull();
  expect(recall(sent, null, "", false, 0)).toBeNull();
  expect(recall([], null, "", true, 0)).toBeNull();
});
