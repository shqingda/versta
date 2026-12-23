import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, test, vi } from "vitest";
import type { Item, ToolCall } from "./mygo";

type HookHost = {
  states: unknown[];
  stateIdx: number;
};

const hookState = vi.hoisted(() => ({ host: null as HookHost | null }));
const viewState = vi.hoisted(() => ({
  busy: false,
  canSend: true,
  sessionId: "sess-1",
  external: false,
  itemsById: {} as Record<string, Item>,
}));
const mocks = vi.hoisted(() => ({
  act: vi.fn((p: unknown) => p),
  continueTurn: vi.fn(),
  cancel: vi.fn(),
  submit: vi.fn(),
  toolOutput: vi.fn(),
}));

vi.mock("react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react")>();
  return {
    ...actual,
    useState: <T,>(initial: T | (() => T)) => {
      const h = hookState.host;
      if (!h) return actual.useState(initial);
      const i = h.stateIdx++;
      if (!(i in h.states)) {
        h.states[i] = typeof initial === "function" ? (initial as () => T)() : initial;
      }
      const set = (next: T | ((prev: T) => T)) => {
        h.states[i] = typeof next === "function" ? (next as (prev: T) => T)(h.states[i] as T) : next;
      };
      return [h.states[i] as T, set] as const;
    },
    useEffect: (fn: () => void, deps?: unknown[]) => {
      if (!hookState.host) return actual.useEffect(fn, deps);
    },
  };
});

vi.mock("./actions", () => ({ act: mocks.act }));
vi.mock("./prefs", () => ({ bi: (_zh: string, en: string) => en }));
vi.mock("./hooks", () => ({
  useView: (selector: (s: unknown) => unknown) =>
    selector({
      composer: { busy: viewState.busy, canSend: viewState.canSend },
      current: viewState.sessionId
        ? { id: viewState.sessionId, external: viewState.external }
        : null,
      items: { byId: viewState.itemsById, order: Object.keys(viewState.itemsById), structureRev: 0 },
    }),
}));
vi.mock("./mygo", () => ({
  Versta: {
    continueTurn: mocks.continueTurn,
    cancel: mocks.cancel,
    submit: mocks.submit,
    toolOutput: mocks.toolOutput,
  },
}));
vi.mock("./locales", () => ({
  messages: {
    continueAction: () => "Continue",
    stopAction: () => "Stop",
    copy: () => "Copy",
    copyOutput: () => "Copy output",
    openSettings: () => "Open Settings",
    done: () => "Done",
    failed: () => "Failed",
    skipped: () => "Skipped",
    stepSeconds: (n: number) => `${n}s`,
    reviewChanges: () => "Review changes",
    loadEarlier: () => "Load earlier",
  },
}));

import { NoticeEntry } from "./components/transcript/NoticeEntry";
import { Node } from "./components/transcript/Entries";
import { ToolEntry } from "./components/transcript/ToolEntry";

function collectElements(
  node: ReactNode,
  out: ReactElement<Record<string, unknown>>[] = [],
): ReactElement<Record<string, unknown>>[] {
  if (Array.isArray(node)) {
    for (const child of node) collectElements(child, out);
    return out;
  }
  if (!isValidElement(node)) return out;
  const el = node as ReactElement<Record<string, unknown>>;
  out.push(el);
  if (typeof el.type === "function") {
    const fn = el.type as (props: Record<string, unknown>) => ReactNode;
    if (fn.name === "Button" || fn.name === "IconButton") {
      collectElements(fn(el.props), out);
    }
  } else if (el.props.children !== undefined) {
    collectElements(el.props.children as ReactNode, out);
  }
  return out;
}

function renderWithHost<P>(fn: (props: P) => ReactNode, props: P, host: HookHost = { states: [], stateIdx: 0 }) {
  host.stateIdx = 0;
  hookState.host = host;
  try {
    return fn(props);
  } finally {
    hookState.host = null;
  }
}

beforeEach(() => {
  viewState.busy = false;
  viewState.canSend = true;
  viewState.sessionId = "sess-1";
  viewState.external = false;
  viewState.itemsById = {};
  mocks.act.mockClear();
  mocks.continueTurn.mockReset().mockResolvedValue(undefined);
  mocks.cancel.mockReset().mockResolvedValue(undefined);
  mocks.submit.mockReset().mockResolvedValue(undefined);
  mocks.toolOutput.mockReset().mockResolvedValue("");
});

describe("NoticeEntry", () => {
  test("detail='continue' calls Versta.continueTurn (never Versta.submit) and disables when !canSend or busy", () => {
    const item: Item = {
      id: "no-reply:3",
      kind: "notice",
      tone: "warn",
      text: "Turn ended without final reply.",
      detail: "continue",
    };

    const htmlEnabled = renderToStaticMarkup(<NoticeEntry item={item} />);
    expect(htmlEnabled).toContain("Continue");
    expect(htmlEnabled).not.toContain("disabled");

    const tree = renderWithHost(NoticeEntry, { item });
    const btn = collectElements(tree).find((el) => el.type === "button");
    expect(btn).toBeDefined();
    expect(btn!.props.disabled).toBe(false);
    (btn!.props.onClick as () => void)();
    expect(mocks.continueTurn).toHaveBeenCalledWith("sess-1");
    expect(mocks.submit).not.toHaveBeenCalled();

    // Disabled when !canSend
    viewState.canSend = false;
    const htmlOffline = renderToStaticMarkup(<NoticeEntry item={item} />);
    expect(htmlOffline).toContain("disabled");

    // Disabled when busy
    viewState.canSend = true;
    viewState.busy = true;
    const htmlBusy = renderToStaticMarkup(<NoticeEntry item={item} />);
    expect(htmlBusy).toContain("disabled");
  });

  test("detail='missing_end' renders Continue button calling Versta.continueTurn", () => {
    const item: Item = {
      id: "turn-missing-end:4",
      kind: "notice",
      tone: "warn",
      text: "No turn end event received.",
      detail: "missing_end",
    };
    const tree = renderWithHost(NoticeEntry, { item });
    const btn = collectElements(tree).find((el) => el.type === "button");
    expect(btn).toBeDefined();
    expect(btn!.props.disabled).toBe(false);
    (btn!.props.onClick as () => void)();
    expect(mocks.continueTurn).toHaveBeenCalledWith("sess-1");
  });

  test("detail='stalled' renders Stop button calling Versta.cancel", () => {
    viewState.busy = true;
    const item: Item = {
      id: "turn-stalled:5",
      kind: "notice",
      tone: "warn",
      text: "Still running with no output for 2m.",
      detail: "stalled",
    };
    const html = renderToStaticMarkup(<NoticeEntry item={item} />);
    expect(html).toContain("Stop");

    const tree = renderWithHost(NoticeEntry, { item });
    const btn = collectElements(tree).find((el) => el.type === "button");
    expect(btn).toBeDefined();
    (btn!.props.onClick as () => void)();
    expect(mocks.cancel).toHaveBeenCalledWith("sess-1");
  });
});

describe("Entries plan_output", () => {
  test("renders plan_output items with tone and redacted text/detail while preserving Chinese and literal [0m", () => {
    const items: Item[] = [
      {
        id: "plan:p1:1",
        kind: "plan_output",
        text: "1. 运行测试 \x1b[32m测试\x1b[0m [0m",
        detail: "token=\x1b[31msecret123\x1b[0m",
      },
      {
        id: "plan-checks:p1",
        kind: "plan_output",
        tone: "bad",
        text: "Verification & Blockers",
        detail: "Unverified · go test",
      },
      {
        id: "plan-review:p1",
        kind: "plan_output",
        tone: "ok",
        text: "Independent Review · Approved",
        detail: "Read-only independent review passed",
      },
      {
        id: "plan-note:p1",
        kind: "plan_output",
        tone: "warn",
        text: "Paused · Plan",
        detail: "Stopped at step 2",
      },
    ];
    for (const it of items) {
      viewState.itemsById[it.id] = it;
    }
    const kids = new Map<string, string[]>();
    const stepHtml = renderToStaticMarkup(<Node id="plan:p1:1" kids={kids} />);
    expect(stepHtml).toContain("1. 运行测试 测试 [0m");
    expect(stepHtml).toContain("token=•••");
    expect(stepHtml).not.toContain("secret123");
    expect(stepHtml).not.toContain("\x1b");

    const checksHtml = renderToStaticMarkup(<Node id="plan-checks:p1" kids={kids} />);
    expect(checksHtml).toContain('data-plan-item="plan-checks:p1"');
    expect(checksHtml).toContain("plan-output sel bad");

    const reviewHtml = renderToStaticMarkup(<Node id="plan-review:p1" kids={kids} />);
    expect(reviewHtml).toContain('data-plan-item="plan-review:p1"');
    expect(reviewHtml).toContain("plan-output sel ok");

    const noteHtml = renderToStaticMarkup(<Node id="plan-note:p1" kids={kids} />);
    expect(noteHtml).toContain('data-plan-item="plan-note:p1"');
    expect(noteHtml).toContain("plan-output sel warn");
  });
});

describe("ToolEntry ANSI & secret redaction separation", () => {
  test("strips ANSI only on terminal tools while preserving literal escapes on non-terminal file reads", async () => {
    const terminalTool: ToolCall = {
      toolCallId: "t1",
      name: "shell",
      kind: "execute",
      status: "completed",
      title: "Run",
      content: [{ type: "terminal", text: "\x1b[32m测试\x1b[0m token=\x1b[31mabc999\x1b[0m" }],
      outputKey: 11,
    };
    const fileTool: ToolCall = {
      toolCallId: "t2",
      name: "read_file",
      kind: "read",
      status: "completed",
      title: "Read",
      content: [{ type: "content", text: 'const esc = "\x1b[31mred\x1b[0m"; const k = "sk-secret123";' }],
      outputKey: 12,
    };

    // Open both entries via hook host so mounted === true.
    const termHost: HookHost = { states: [true, true], stateIdx: 0 };
    const termTree = renderWithHost(ToolEntry, { tool: terminalTool, turn: 1 }, termHost);
    const termEls = collectElements(termTree);
    const termPre = termEls.find((el) => el.type === "pre");
    expect(termPre?.props.children).toBe("测试 token=•••");

    const termCopy = termEls.find((el) => typeof el.type === "function" && (el.type as { name?: string }).name === "CopyButton");
    mocks.toolOutput.mockResolvedValueOnce("\x1b[33mfull\x1b[0m bearer tok123");
    const termCopied = await (termCopy!.props.text as () => Promise<string>)();
    expect(termCopied).toBe("full bearer •••");

    const fileHost: HookHost = { states: [true, true], stateIdx: 0 };
    const fileTree = renderWithHost(ToolEntry, { tool: fileTool, turn: 1 }, fileHost);
    const fileEls = collectElements(fileTree);
    const filePre = fileEls.find((el) => el.type === "pre");
    // Literal \x1b[31m in source file MUST be preserved; secret still masked!
    expect(filePre?.props.children).toBe('const esc = "\x1b[31mred\x1b[0m"; const k = "sk-•••";');

    const fileCopy = fileEls.find((el) => typeof el.type === "function" && (el.type as { name?: string }).name === "CopyButton");
    mocks.toolOutput.mockResolvedValueOnce('raw \x1b(B api_key="topsecret"');
    const fileCopied = await (fileCopy!.props.text as () => Promise<string>)();
    expect(fileCopied).toBe('raw \x1b(B api_key=•••');
  });
});
