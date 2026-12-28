import { isValidElement, type ReactElement, type ReactNode } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, test, vi } from "vitest";
import type { Item, RestView, ToolCall } from "./mygo";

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
  rest: undefined as RestView | undefined,
}));
const mocks = vi.hoisted(() => ({
  act: vi.fn((p: unknown) => p),
  continueTurn: vi.fn(),
  cancel: vi.fn(),
  dismissRest: vi.fn(),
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
    useLayoutEffect: (fn: () => void, deps?: unknown[]) => {
      if (!hookState.host) return actual.useLayoutEffect(fn, deps);
    },
    useRef: <T,>(initial: T) => (hookState.host ? { current: initial } : actual.useRef(initial)),
  };
});

vi.mock("./actions", () => ({ act: mocks.act }));
vi.mock("./prefs", () => ({ bi: (_zh: string, en: string) => en }));
vi.mock("./hooks", () => ({
  useView: (selector: (s: unknown) => unknown) =>
    selector({
      composer: { busy: viewState.busy, canSend: viewState.canSend, rest: viewState.rest },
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
    dismissRest: mocks.dismissRest,
    submit: mocks.submit,
    toolOutput: mocks.toolOutput,
  },
}));
vi.mock("./locales", () => ({
  messages: {
    continueAction: () => "Continue",
    stopAction: () => "Stop",
    close: () => "Close",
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

import { RestBar } from "./components/dock/Cards";
import { NoticeEntry } from "./components/transcript/NoticeEntry";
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
  viewState.rest = undefined;
  viewState.itemsById = {};
  mocks.act.mockClear();
  mocks.continueTurn.mockReset().mockResolvedValue(undefined);
  mocks.cancel.mockReset().mockResolvedValue(undefined);
  mocks.dismissRest.mockReset().mockResolvedValue(undefined);
  mocks.submit.mockReset().mockResolvedValue(undefined);
  mocks.toolOutput.mockReset().mockResolvedValue("");
});

/** The bar's buttons, as a click would find them. */
function barButtons() {
  return collectElements(renderWithHost(RestBar, {})).filter((el) => el.type === "button");
}

describe("RestBar", () => {
  test("goes on with the turn (never submits the draft), and not while busy or offline", () => {
    viewState.rest = { item: "no-reply:3", text: "Stopped partway", action: "continue" };
    expect(renderToStaticMarkup(<RestBar />)).toContain("Continue");
    const [go] = barButtons();
    expect(go!.props.disabled).toBe(false);
    (go!.props.onClick as () => void)();
    expect(mocks.continueTurn).toHaveBeenCalledWith("sess-1");
    expect(mocks.submit).not.toHaveBeenCalled();
    viewState.canSend = false;
    expect(barButtons()[0]!.props.disabled).toBe(true);
    viewState.canSend = true;
    viewState.busy = true;
    expect(barButtons()[0]!.props.disabled).toBe(true);
  });

  test("stops a turn that went quiet", () => {
    viewState.busy = true;
    viewState.rest = { item: "turn-stalled:5", text: "No new output for 2m", action: "stop" };
    const [stop] = barButtons();
    expect(stop!.props.disabled).toBe(false);
    (stop!.props.onClick as () => void)();
    expect(mocks.cancel).toHaveBeenCalledWith("sess-1");
  });

  test("is put away by its close button", () => {
    viewState.rest = { item: "no-reply:3", text: "Stopped partway", action: "continue" };
    (barButtons()[1]!.props.onClick as () => void)();
    expect(mocks.dismissRest).toHaveBeenCalledWith("sess-1", "no-reply:3");
  });
});

describe("NoticeEntry", () => {
  test("tells how a turn came to rest once: over the composer, else in a line without buttons", () => {
    const item: Item = { id: "no-reply:3", kind: "notice", tone: "warn", text: "Stopped partway", detail: "continue" };
    const line = renderToStaticMarkup(<NoticeEntry item={item} />);
    expect(line).toContain("Stopped partway");
    expect(line).not.toContain("<button");
    viewState.rest = { item: "no-reply:3", text: "Stopped partway", action: "continue" };
    expect(renderToStaticMarkup(<NoticeEntry item={item} />)).toBe("");
  });

  test("a warning with more to tell keeps its summary, and one without has no button", () => {
    const item: Item = { id: "n:1", kind: "notice", tone: "warn", text: "Switched model" };
    expect(renderToStaticMarkup(<NoticeEntry item={item} />)).not.toContain("<button");
    expect(renderToStaticMarkup(<NoticeEntry item={{ ...item, detail: "why" }} />)).toContain("<button");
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
