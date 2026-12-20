import { renderToStaticMarkup } from "react-dom/server";
import { expect, test, vi } from "vitest";
import { DiffPreview } from "./components/Preview";
import type { FileDiff } from "./mygo";

vi.mock("./prefs", () => ({ bi: (_: string, en: string) => en }));
vi.mock("./locales", () => ({ messages: { markdownPreview: () => "Preview" } }));
test("snapshot labels respect absence and distinguish unavailable versions", () => {
  const diff: FileDiff = { path: "a.png", operation: "add", added: 0, removed: 0, hunks: [], newImage: "data:image/png;base64,AA==" };
  const draw = () => renderToStaticMarkup(<DiffPreview title={diff.path} diff={diff}>Source</DiffPreview>);
  expect(draw()).not.toContain("Before");
  diff.operation = "modify";
  expect(draw()).toContain("Preview unavailable");
  diff.operation = "delete";
  diff.oldImage = diff.newImage;
  delete diff.newImage;
  expect(draw()).not.toContain("After");
  expect(draw()).toContain("Before");
});
