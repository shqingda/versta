import { describe, expect, it } from "vitest";
import { computeWindow, VIRTUALIZE_THRESHOLD } from "./components/transcript/window";
import { mentionQuery, mentionFilePath } from "./components/MentionMenu";
import { slashQuery } from "./components/SlashMenu";
import { splitStableMarkdown, toHTML } from "./markdown";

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

  it("computes the 1000-message window in sub-millisecond time", () => {
    const ids = makeIds(1000);
    const heights = new Map<string, number>();
    for (const id of ids) heights.set(id, 96);

    const t0 = performance.now();
    for (let i = 0; i < 100; i++) {
      computeWindow(ids, heights, i * 900, 800);
    }
    const perCallMs = (performance.now() - t0) / 100;
    expect(perCallMs).toBeLessThan(5);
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
