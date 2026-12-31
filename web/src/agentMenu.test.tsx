import { renderToStaticMarkup } from "react-dom/server";
import { expect, test, vi } from "vitest";
import { AgentMenu } from "./components/AgentMenu";
import { draftTargets, messageExcerpt } from "./components/sidebar/agentDraft";
import type { AgentOption } from "./mygo";

vi.mock("./actions", () => ({ act: vi.fn() }));
vi.mock("./mygo", () => ({ Versta: {} }));
vi.mock("./prefs", () => ({ bi: (zh: string) => zh }));
vi.mock("./locales", () => ({ messages: { clauseSeparator: () => "，", signInAgent: () => "登录…" } }));

const agents: AgentOption[] = [
  { id: "", name: "Ogma（内置）", switchLabel: "本会话", providers: [{ id: "xai", name: "xAI" }] },
  { id: "pi", name: "Pi", switchLabel: "新会话", providers: [{ id: "kimi", name: "Kimi" }] },
  { id: "codex", name: "Codex", switchLabel: "新会话，登录…", signIn: true },
];

test("only the switcher names the session affected by a choice", () => {
  const menu = (switching: boolean) => renderToStaticMarkup(
    <AgentMenu agents={agents} current="" provider="xai" switching={switching} pick={vi.fn()} />
  );
  const live = menu(true);
  expect(live).toContain('title="Ogma（内置），xAI"');
  expect(live).toContain('title="Pi，新会话"');
  expect(live).toContain('title="Codex，新会话，登录…"');
  const defaults = menu(false);
  expect(defaults).not.toContain("新会话");
  expect(defaults).toContain('title="Codex，登录…"');
});

test("a draft keeps only one message excerpt from the active session", () => {
  let text = "  selected\n";
  const closest = vi.fn<() => object | null>(() => ({}));
  const selection = {
    rangeCount: 1, isCollapsed: false, toString: () => text,
    getRangeAt: () => ({ commonAncestorContainer: { nodeType: 3, parentElement: { closest } } }),
  };
  const capture = () => messageExcerpt("source", selection as unknown as Selection);
  const excerpt = capture();
  text = "";
  expect(excerpt).toEqual({ source: "source", text: "  selected\n" });
  expect(draftTargets(agents, "", "source", excerpt).map(a => a.id)).toEqual(["pi"]);
  expect(draftTargets(agents, "", "switched", excerpt)).toEqual([]);
  expect(draftTargets(agents, "", "source")).toEqual([]);
  expect(capture()).toBeUndefined();
  text = "other";
  closest.mockReturnValueOnce(null);
  expect(capture()).toBeUndefined();
  selection.rangeCount = 2;
  expect(capture()).toBeUndefined();
  selection.rangeCount = 1;
  selection.isCollapsed = true;
  expect(capture()).toBeUndefined();
});
