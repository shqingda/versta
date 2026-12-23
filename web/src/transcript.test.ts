import { describe, expect, it } from "vitest";
import { computeWindow, VIRTUALIZE_THRESHOLD } from "./components/transcript/window";
import { mentionQuery, mentionFilePath } from "./components/MentionMenu";
import { completed } from "./components/dock/completions";
import { slashQuery } from "./components/SlashMenu";
import { fileLink, splitStableMarkdown, toChatHTML, toHTML } from "./markdown";

const makeIds = (n: number) => Array.from({ length: n }, (_, i) => `msg-${i}`);

describe("Transcript computeWindow", () => {
  it("renders all items without spacers at or below threshold", () => {
    const ids = makeIds(VIRTUALIZE_THRESHOLD);
    const w = computeWindow(ids, new Map(), 0, 800);
    expect(w).toEqual({ start: 0, end: VIRTUALIZE_THRESHOLD, topPad: 0, bottomPad: 0 });
  });

  it("mounts only the visible window for a 1000-message session", () => {
    const ids = makeIds(1000);
    const heights = new Map<string, number>();
    // Mix of short user prompts (60px) and longer replies (140px)
    let total = 0;
    for (let i = 0; i < ids.length; i++) {
      const h = i % 2 === 0 ? 60 : 140;
      heights.set(ids[i]!, h);
      total += h;
    }

    const viewport = 800;
    for (const scrollTop of [0, Math.floor(total / 2), total - viewport]) {
      const w = computeWindow(ids, heights, scrollTop, viewport);
      const mounted = w.end - w.start;
      expect(mounted).toBeGreaterThan(0);
      expect(mounted).toBeLessThan(40); // << 1000

      let visibleHeight = 0;
      for (let i = w.start; i < w.end; i++) visibleHeight += heights.get(ids[i]!)!;
      expect(w.topPad + visibleHeight + w.bottomPad).toBe(total);
    }

    // At the bottom of a 1000-message session, the last message is mounted.
    const bottom = computeWindow(ids, heights, total - viewport, viewport);
    expect(bottom.end).toBe(1000);
    expect(bottom.bottomPad).toBe(0);
    expect(bottom.topPad).toBeGreaterThan(0);
  });

  it("virtualizes the 81st message without losing the tail", () => {
    const w = computeWindow(makeIds(81), new Map(), 81 * 88 - 800, 800);
    expect(w.start).toBeGreaterThan(0);
    expect(w.end).toBe(81);
    expect(w.bottomPad).toBe(0);
  });
});

describe("mentionQuery", () => {
  it("matches @ at start or after whitespace, ignores emails and closed tokens", () => {
    expect(mentionQuery("@", 1)).toEqual({ start: 0, end: 1, query: "" });
    expect(mentionQuery("fix @view/set", 13)).toEqual({ start: 4, end: 13, query: "view/set" });
    expect(mentionQuery("email a@b.com", 13)).toBeNull();
    expect(mentionQuery("fix @file.go next", 17)).toBeNull();
  });
});

describe("slashQuery", () => {
  it("matches / at start or after @mention whitespace", () => {
    expect(slashQuery("/rev", 4)).toEqual({ start: 0, end: 4, query: "rev" });
    expect(slashQuery("@go.mod /", 9)).toEqual({ start: 8, end: 9, query: "" });
    expect(slashQuery("@go.mod /rev", 12)).toEqual({ start: 8, end: 12, query: "rev" });
    expect(slashQuery("a/b", 3)).toBeNull();
  });
});

it("completes with one space after, reusing the one there is", () => {
  expect(completed("/rev", 0, 4, "/review")).toEqual(["/review ", 8]);
  expect(completed("/rev main", 0, 4, "/review")).toEqual(["/review main", 8]);
  expect(completed("see @go now", 4, 7, "@go.mod")).toEqual(["see @go.mod now", 12]);
  expect(completed("see @go", 4, 7, "@go.mod")).toEqual(["see @go.mod ", 12]);
});

it("only previews file mentions in the composer", () => {
  expect(mentionFilePath("@AGENTS.md")).toBe("AGENTS.md");
  expect(mentionFilePath("＠src/main.ts")).toBe("src/main.ts");
  for (const token of ["@src/", "@session:test", "@会话:测试", "@agent:test", "@mcp://test"]) {
    expect(mentionFilePath(token)).toBeUndefined();
  }
});

describe("splitStableMarkdown", () => {
  it("splits completed paragraphs and closed code fences without splitting open fences", () => {
    const text = "First paragraph.\n\n```go\nfunc a() {\n\n  return\n}\n```\n\nSecond paragraph streaming";
    const [stable, tail] = splitStableMarkdown(text);
    expect(stable).toBe("First paragraph.\n\n```go\nfunc a() {\n\n  return\n}\n```\n\n");
    expect(tail).toBe("Second paragraph streaming");
    expect(toHTML(stable) + toHTML(tail)).toBe(toHTML(text));

    // Unclosed fence must stay in tail.
    const openFence = "Intro\n\n```ts\nconst x = 1;\n\nconst y = 2;";
    const [s2, t2] = splitStableMarkdown(openFence);
    expect(s2).toBe("Intro\n\n");
    expect(t2).toBe("```ts\nconst x = 1;\n\nconst y = 2;");
  });

  it("does not split before list continuations", () => {
    const listText = "- item 1\n\n- item 2";
    const [stable, tail] = splitStableMarkdown(listText);
    expect(stable).toBe("");
    expect(tail).toBe(listText);
  });
});

describe("fileLink", () => {
  it("takes paths with and without a line, and no address", () => {
    expect(fileLink("src/a.ts")).toEqual({ path: "src/a.ts", line: 0 });
    expect(fileLink("a.ts:12")).toEqual({ path: "a.ts", line: 12 });
    expect(fileLink("/x/a%20b.ts:12:3")).toEqual({ path: "/x/a b.ts", line: 12 });
    expect(fileLink("file:///x/a.ts#L7-L9")).toEqual({ path: "/x/a.ts", line: 7 });
    for (const href of ["https://a.b/c", "javascript:alert(1)", "//a.b/c", "#top", "data:text/html,x"]) expect(fileLink(href)).toBeUndefined();
  });
  it("shows only in a conversation", () => {
    expect(toHTML("[a](src/a.ts)")).toBe("<p>a</p>\n");
    expect(toChatHTML('[a](src/a.ts:3)')).toBe('<p><a href="#" data-path="src/a.ts" data-line="3" title="src/a.ts">a</a></p>\n');
    expect(toChatHTML('[a](<x" onclick="y>)')).not.toContain('" onclick="');
  });
});
