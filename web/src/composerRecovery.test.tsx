import { isValidElement, type ReactElement, type ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import type { ComposerView, Connection, CurrentView, SendResolutionView } from "./mygo";

type EffectCleanup = (() => void) | void;
type HookHost = {
  refs: Array<{ current: unknown }>;
  states: unknown[];
  effects: Array<{ deps?: unknown[]; cleanup?: EffectCleanup }>;
  layoutEffects: Array<{ deps?: unknown[]; cleanup?: EffectCleanup }>;
  memos: Array<{ deps?: unknown[]; value: unknown }>;
  subs: Array<{ unsub?: () => void; subscribe?: (cb: () => void) => () => void; value?: unknown }>;
  refIdx: number;
  stateIdx: number;
  effectIdx: number;
  layoutIdx: number;
  memoIdx: number;
  subIdx: number;
  dirty: boolean;
  onNotify?: () => void;
};

let activeHost: HookHost | null = null;
const contextValues = new Map<unknown, unknown>();

function createHost(): HookHost {
  return {
    refs: [],
    states: [],
    effects: [],
    layoutEffects: [],
    memos: [],
    subs: [],
    refIdx: 0,
    stateIdx: 0,
    effectIdx: 0,
    layoutIdx: 0,
    memoIdx: 0,
    subIdx: 0,
    dirty: false,
  };
}

function depsChanged(prev?: unknown[], next?: unknown[]): boolean {
  if (!prev || !next || prev.length !== next.length) return true;
  return prev.some((v, i) => !Object.is(v, next[i]));
}

const mocks = vi.hoisted(() => ({
  setDraft: vi.fn<(...args: unknown[]) => Promise<string>>(),
  setPendingDrafts: vi.fn<(...args: unknown[]) => Promise<void>>(),
  submit: vi.fn<(...args: unknown[]) => Promise<void>>(),
  steer: vi.fn<(...args: unknown[]) => Promise<void>>(),
  dismissSendResolution: vi.fn<(...args: unknown[]) => Promise<void>>(),
  detach: vi.fn<(...args: unknown[]) => Promise<void>>(),
  reportFailure: vi.fn(),
  reportSendFailure: vi.fn(),
  attachImages: vi.fn(),
  attachFiles: vi.fn(),
  dismissFailure: vi.fn(),
  attachmentsState: {
    pending: false,
    failed: false,
    failedBatch: null as { files: string[]; message: string } | null,
    blocked: false,
  },
  view: {
    app: { connection: "ready" as Connection, returnKey: "" },
    current: { id: "s1", state: "idle" } as CurrentView | null,
    composer: {
      draft: "",
      draftFor: "s1",
      draftBase: "base-0",
      draftRev: 0,
      placeholder: "Ask",
      canSend: true,
      canEdit: true,
      busy: false,
      queued: [],
      commands: [],
      attachments: [],
      resolvedSend: undefined as SendResolutionView | undefined,
    } as ComposerView,
  },
}));

vi.mock("react", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react")>();
  return {
    ...actual,
    useRef: <T,>(initial: T) => {
      const h = activeHost;
      if (!h) return actual.useRef(initial);
      const i = h.refIdx++;
      if (!(i in h.refs)) h.refs[i] = { current: initial };
      return h.refs[i] as { current: T };
    },
    useState: <T,>(initial: T | (() => T)) => {
      const h = activeHost;
      if (!h) return actual.useState(initial);
      const i = h.stateIdx++;
      if (!(i in h.states)) {
        h.states[i] = typeof initial === "function" ? (initial as () => T)() : initial;
      }
      const set = (next: T | ((prev: T) => T)) => {
        const value = typeof next === "function" ? (next as (prev: T) => T)(h.states[i] as T) : next;
        if (!Object.is(h.states[i], value)) {
          h.states[i] = value;
          h.dirty = true;
          h.onNotify?.();
        }
      };
      return [h.states[i] as T, set] as const;
    },
    useCallback: <T extends (...args: never[]) => unknown>(fn: T, deps: unknown[]) => {
      const h = activeHost;
      if (!h) return actual.useCallback(fn, deps);
      const i = h.memoIdx++;
      const prev = h.memos[i];
      if (!prev || depsChanged(prev.deps, deps)) {
        h.memos[i] = { deps, value: fn };
      }
      return h.memos[i]!.value as T;
    },
    useMemo: <T,>(factory: () => T, deps: unknown[]) => {
      const h = activeHost;
      if (!h) return actual.useMemo(factory, deps);
      const i = h.memoIdx++;
      const prev = h.memos[i];
      if (!prev || depsChanged(prev.deps, deps)) {
        h.memos[i] = { deps, value: factory() };
      }
      return h.memos[i]!.value as T;
    },
    useContext: <T,>(ctx: React.Context<T>) => {
      if (!activeHost) return actual.useContext(ctx);
      if (contextValues.has(ctx)) return contextValues.get(ctx) as T;
      return null as T;
    },
    useLayoutEffect: (fn: () => EffectCleanup, deps?: unknown[]) => {
      const h = activeHost;
      if (!h) return actual.useLayoutEffect(fn, deps);
      const i = h.layoutIdx++;
      const prev = h.layoutEffects[i];
      if (!prev || depsChanged(prev.deps, deps)) {
        prev?.cleanup?.();
        const cleanup = fn();
        h.layoutEffects[i] = { deps, cleanup };
      }
    },
    useEffect: (fn: () => EffectCleanup, deps?: unknown[]) => {
      const h = activeHost;
      if (!h) return actual.useEffect(fn, deps);
      const i = h.effectIdx++;
      const prev = h.effects[i];
      if (!prev || depsChanged(prev.deps, deps)) {
        prev?.cleanup?.();
        const cleanup = fn();
        h.effects[i] = { deps, cleanup };
      }
    },
    useSyncExternalStore: <T,>(subscribe: (cb: () => void) => () => void, getSnapshot: () => T) => {
      const h = activeHost;
      if (!h) return actual.useSyncExternalStore(subscribe, getSnapshot, getSnapshot);
      const i = h.subIdx++;
      const slot = h.subs[i];
      if (!slot || slot.subscribe !== subscribe) {
        slot?.unsub?.();
        const unsub = subscribe(() => {
          h.dirty = true;
          h.onNotify?.();
        });
        h.subs[i] = { subscribe, unsub, value: getSnapshot() };
      } else {
        slot.value = getSnapshot();
      }
      return h.subs[i]!.value as T;
    },
  };
});

vi.mock("./actions", () => ({
  act: vi.fn((p: unknown) => p),
  reportFailure: mocks.reportFailure,
}));
vi.mock("./hooks", () => ({
  useView: (selector: (s: unknown) => unknown) => selector(mocks.view),
  useControl: vi.fn(),
  useDismiss: vi.fn(),
}));
vi.mock("./store", () => ({
  getState: () => mocks.view,
}));
vi.mock("./prefs", () => ({ bi: (_zh: string, en: string) => en }));
vi.mock("./mygo", () => ({
  Versta: {
    setDraft: mocks.setDraft,
    setPendingDrafts: mocks.setPendingDrafts,
    submit: mocks.submit,
    steer: mocks.steer,
    dismissSendResolution: mocks.dismissSendResolution,
    detach: mocks.detach,
  },
}));
vi.mock("./components/dock/SendFailure", () => ({
  reportSendFailure: mocks.reportSendFailure,
  SendFailure: () => null,
}));
vi.mock("./components/dock/useAttachments", () => ({
  useAttachments: () => ({
    attachImages: mocks.attachImages,
    attachFiles: mocks.attachFiles,
    pending: mocks.attachmentsState.pending,
    failed: mocks.attachmentsState.failed,
    failedBatch: mocks.attachmentsState.failedBatch,
    dismissFailure: mocks.dismissFailure,
    blocked: () => mocks.attachmentsState.blocked || mocks.attachmentsState.failed || mocks.attachmentsState.pending,
  }),
}));
vi.mock("./components/dock/useComposerMeasure", () => ({
  useComposerMeasure: () => ({ measure: { current: null }, wrapped: false }),
}));
vi.mock("./components/dock/completions", () => ({
  useSlash: () => ({ items: [], sel: 0, setSel: vi.fn(), pick: vi.fn(), reopen: vi.fn(), onKey: () => false }),
  useMentions: () => ({ items: [], sel: 0, setSel: vi.fn(), pick: vi.fn(), reopen: vi.fn(), dismiss: vi.fn(), onKey: () => false }),
}));
vi.mock("./components/dock/AddMenu", () => ({ AddMenu: () => null }));
vi.mock("./components/SlashMenu", () => ({ SlashMenu: () => null }));
vi.mock("./components/MentionMenu", () => ({ MentionMenu: () => null }));
vi.mock("./components/dock/ComposerToolbar", () => ({ ComposerToolbar: () => null }));
vi.mock("./locales", () => ({
  messages: {
    addToPrompt: () => "Add to prompt",
    attachmentDiscardBatch: () => "Discard failed batch",
    attachmentFailedBanner: () => "Attachment unconfirmed. Discard the failed batch before retrying.",
    attachmentFailedFiles: (files: string) => `Attachments unconfirmed (${files}). Discard the failed batch before retrying.`,
    attachmentOffline: () => "Offline or busy; cannot attach files right now.",
    close: () => "Close",
    composerPlaceholder: () => "Ask anything",
    copy: () => "Copy",
    detach: (name: string) => `Detach ${name}`,
    draftConflict: () => "Draft was edited in another window. Choose which version to keep.",
    draftKeepLocal: () => "Keep local copy",
    draftOfflinePending: () => "Offline. Draft pending. Keep this window open.",
    draftPending: () => "Saving draft…",
    draftRetrying: () => "Retrying draft save…",
    draftSaveFailed: () => "Draft not saved. Copy text, retry, or reopen.",
    draftUseServer: () => "Use latest version",
    retry: () => "Retry",
    sendUnconfirmed: () => "Send unconfirmed. Check the conversation before resending.",
    unsavedDraftCloseWarning: () => "Unsaved offline drafts remain.",
  },
}));

import { Composer } from "./components/dock/Composer";
import { ComposerAttachments } from "./components/dock/ComposerAttachments";
import { ComposerInput } from "./components/dock/ComposerInput";
import { ComposerTarget, type ComposerActions } from "./composerActions";
import { resetDraftWritesForTest, useDraft } from "./components/dock/useDraft";
import { resetSendRecoveryForTest, useComposerSubmit } from "./components/dock/useComposerSubmit";

function mount<T>(renderFn: () => T) {
  const host = createHost();
  function render(): T {
    let result!: T;
    let guard = 0;
    do {
      host.dirty = false;
      activeHost = host;
      host.refIdx = 0;
      host.stateIdx = 0;
      host.effectIdx = 0;
      host.layoutIdx = 0;
      host.memoIdx = 0;
      host.subIdx = 0;
      try {
        result = renderFn();
      } finally {
        activeHost = null;
      }
      if (++guard > 15) throw new Error("too many synchronous renders");
    } while (host.dirty);
    return result;
  }
  function unmount() {
    for (const e of host.effects) e?.cleanup?.();
    for (const e of host.layoutEffects) e?.cleanup?.();
    for (const s of host.subs) s?.unsub?.();
  }
  return { render, unmount };
}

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
    // Expand simple leaf/presentational components without corrupting Composer's hook host.
    if (fn === ComposerAttachments || fn.name === "Button" || fn.name === "IconButton") {
      collectElements(fn(el.props), out);
    }
  } else if (el.props.children !== undefined) {
    collectElements(el.props.children as ReactNode, out);
  }
  return out;
}

function textOf(node: ReactNode): string {
  if (typeof node === "string" || typeof node === "number") return String(node);
  if (Array.isArray(node)) return node.map(textOf).join("");
  if (isValidElement(node)) {
    const el = node as ReactElement<Record<string, unknown>>;
    if (typeof el.type === "function") {
      const fn = el.type as (props: Record<string, unknown>) => ReactNode;
      if (fn.name === "Button" || fn.name === "IconButton") return textOf(fn(el.props));
    }
    return textOf(el.props.children as ReactNode);
  }
  return "";
}

async function flushMicrotasks(n = 6) {
  for (let i = 0; i < n; i++) await Promise.resolve();
}

const windowListeners = new Map<string, Set<EventListener>>();

beforeEach(() => {
  windowListeners.clear();
  contextValues.clear();
  vi.stubGlobal("window", {
    addEventListener: (type: string, fn: EventListener) => {
      if (!windowListeners.has(type)) windowListeners.set(type, new Set());
      windowListeners.get(type)!.add(fn);
    },
    removeEventListener: (type: string, fn: EventListener) => {
      windowListeners.get(type)?.delete(fn);
    },
  });
  vi.stubGlobal("document", {
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  });
  vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => {
    cb(0);
    return 1;
  });

  resetDraftWritesForTest();
  resetSendRecoveryForTest();

  mocks.setDraft.mockReset().mockImplementation(async (_id, text, _base, writeID) => `hash(${String(text)}):${String(writeID)}`);
  mocks.setPendingDrafts.mockReset().mockResolvedValue(undefined);
  mocks.submit.mockReset().mockResolvedValue(undefined);
  mocks.steer.mockReset().mockResolvedValue(undefined);
  mocks.dismissSendResolution.mockReset().mockResolvedValue(undefined);
  mocks.detach.mockReset().mockResolvedValue(undefined);
  mocks.reportFailure.mockReset();
  mocks.reportSendFailure.mockReset();
  mocks.attachImages.mockReset();
  mocks.attachFiles.mockReset();
  mocks.dismissFailure.mockReset();
  mocks.attachmentsState = { pending: false, failed: false, failedBatch: null, blocked: false };

  mocks.view.app = { connection: "ready", returnKey: "" };
  mocks.view.current = { id: "s1", state: "idle" } as CurrentView;
  mocks.view.composer = {
    draft: "",
    draftFor: "s1",
    draftBase: "base-0",
    draftRev: 0,
    placeholder: "Ask",
    canSend: true,
    canEdit: true,
    busy: false,
    queued: [],
    commands: [],
    attachments: [],
    resolvedSend: undefined,
  } as ComposerView;
});

afterEach(() => {
  vi.unstubAllGlobals();
});

test("draft ACK before prompt ACK does not resurrect submitted text", async () => {
  const area = { current: null };
  const app = mount(() => useDraft(area));
  try {
    app.render().setText("sent");
    let draft = app.render();
    windowListeners.get("blur")?.forEach(fn => fn({} as Event));
    const token = mocks.setDraft.mock.calls[0]![3];
    const send = draft.beginSubmit();
    await flushMicrotasks();
    mocks.view.composer = { ...mocks.view.composer, draftBase: "hash(sent):" + token, draft: "sent" };
    draft = app.render();
    expect(send.ownsDraft()).toBe(true);
    draft.commitSubmit("s1", "sent", send.previousDraft);
    expect(app.render().text).toBe("");
    expect(mocks.setDraft).toHaveBeenLastCalledWith("s1", "", "hash(sent):" + token, expect.any(String));
  } finally { app.unmount(); }
});

describe("concurrent typing + send ACK & rejection recovery", () => {
  test("clears sent text cleanly on submit so concurrent follow-up typing never concatenates or gets wiped on ACK", async () => {
    let ackSubmit!: () => void;
    mocks.submit.mockImplementationOnce(
      () => new Promise<void>((resolve) => { ackSubmit = resolve; }),
    );
    const area = { current: null };

    const app = mount(() => {
      const draft = useDraft(area);
      const sub = useComposerSubmit({
        sessionId: "s1",
        text: draft.text,
        sendable: draft.text.trim() !== "",
        busy: false,
        resolvedSend: mocks.view.composer.resolvedSend,
        onSubmitStart: draft.beginSubmit,
        onSubmitCommit: draft.commitSubmit,
        onRestoreDirect: draft.restoreSubmit,
        onClearMatchingDraft: draft.clearMatchingDraft,
      });
      return { draft, sub };
    });

    try {
      let state = app.render();
      state.draft.setText("first message");
      state = app.render();

      state.sub.send(false);
      state = app.render();
      // Immediately cleared on dispatch so follow-up typing starts fresh.
      expect(state.draft.text).toBe("");
      expect(mocks.submit).toHaveBeenCalledWith("s1", "first message", "");

      // User types a follow-up BEFORE kernel ACK arrives.
      state.draft.setText("second message");
      state = app.render();
      expect(state.draft.text).toBe("second message");

      // Kernel ACKs "first message".
      ackSubmit();
      await flushMicrotasks();
      state = app.render();

      // Must contain ONLY "second message" — no concatenation and no wipe!
      expect(state.draft.text).toBe("second message");
      expect(state.sub.recoveryItems).toEqual([]);
    } finally {
      app.unmount();
    }
  });

  test("explicit rejection restores directly if empty, or surfaces independent recovery entry when user already typed new text", async () => {
    mocks.submit
      .mockRejectedValueOnce(new Error("busy: turn running"))
      .mockRejectedValueOnce(new Error("busy: turn running"));
    const area = { current: null };

    const app = mount(() => {
      const draft = useDraft(area);
      const sub = useComposerSubmit({
        sessionId: "s1",
        text: draft.text,
        sendable: draft.text.trim() !== "",
        busy: false,
        resolvedSend: mocks.view.composer.resolvedSend,
        onSubmitStart: draft.beginSubmit,
        onSubmitCommit: draft.commitSubmit,
        onRestoreDirect: draft.restoreSubmit,
        onClearMatchingDraft: draft.clearMatchingDraft,
      });
      return { draft, sub };
    });

    try {
      // Case 1: No new typing -> restores directly.
      let state = app.render();
      state.draft.setText("retry me");
      state = app.render();
      state.sub.send(false);
      await flushMicrotasks();
      state = app.render();
      expect(state.draft.text).toBe("retry me");
      expect(mocks.reportFailure).toHaveBeenCalledTimes(1);
      expect(state.sub.recoveryItems).toHaveLength(0);

      // Case 2: User already typed new text -> NEVER overwrites new text; surfaces recovery item.
      let rejectSecond!: (err: Error) => void;
      mocks.submit.mockReset().mockImplementationOnce(
        () => new Promise<void>((_, reject) => { rejectSecond = reject; }),
      );
      state.sub.send(false);
      state = app.render();
      state.draft.setText("brand new input");
      state = app.render();

      rejectSecond(new Error("busy: rejected"));
      await flushMicrotasks();
      state = app.render();

      expect(state.draft.text).toBe("brand new input");
      expect(state.sub.recoveryItems).toHaveLength(1);
      expect(state.sub.recoveryItems[0]!.text).toBe("retry me");

      // Restoring appends instead of overwriting new input.
      state.sub.restoreRecovery(state.sub.recoveryItems[0]!, state.draft.text, (val) => state.draft.setText(val));
      state = app.render();
      expect(state.draft.text).toBe("brand new input\nretry me");
      expect(state.sub.recoveryItems).toHaveLength(0);
    } finally {
      app.unmount();
    }
  });
});

describe("reconnect resolvedSend reconciliation", () => {
  test.each(["w0","w1"])("completed receipt clears only original draft revision, current token %s", async (token) => {
    mocks.view.composer.draft = "ship this once";
    mocks.view.composer.draftBase = "hash-ship:w0";
    mocks.submit.mockRejectedValueOnce(new Error("uncertain: Send unconfirmed (cmd-42)"));
    const area = { current: null };

    const app = mount(() => {
      const draft = useDraft(area);
      const sub = useComposerSubmit({
        sessionId: "s1",
        text: draft.text,
        sendable: true,
        busy: false,
        resolvedSend: mocks.view.composer.resolvedSend,
        onSubmitStart: draft.beginSubmit,
        onSubmitCommit: draft.commitSubmit,
        onRestoreDirect: draft.restoreSubmit,
        onClearMatchingDraft: draft.clearMatchingDraft,
      });
      return { draft, sub };
    });

    try {
      let state = app.render();
      expect(state.draft.text).toBe("ship this once");

      // Submit fails with uncertain (mid-flight disconnect).
      state.sub.send(false);
      await flushMicrotasks();
      state = app.render();

      expect(mocks.submit).toHaveBeenCalledTimes(1); // NEVER auto-resends
      expect(state.sub.recoveryItems).toHaveLength(1);
      expect(state.sub.recoveryItems[0]!.kind).toBe("uncertain");
      expect(state.sub.recoveryItems[0]!.commandId).toBe("cmd-42");

      // Disconnect then reconnect with resolvedSend status === "completed".
      mocks.view.app.connection = "disconnected";
      app.render();

      mocks.view.app.connection = "ready";
      mocks.view.composer = {
        ...mocks.view.composer,
        draft: "ship this once",
        draftBase: "hash-ship:" + token,
        resolvedSend: {
          id: "cmd-42",
          sessionId: "s1",
          method: "session.prompt",
          status: "completed",
          text: "ship this once",
        },
      };
      state = app.render();
      await flushMicrotasks();
      state = app.render();

      expect(state.draft.text).toBe(token === "w0" ? "" : "ship this once");
      expect(state.sub.recoveryItems).toHaveLength(0);
      expect(mocks.dismissSendResolution).toHaveBeenCalledWith("cmd-42");
      if (token === "w1") expect(mocks.setDraft).not.toHaveBeenCalled();
      else expect(mocks.setDraft).toHaveBeenCalledWith("s1", "", "hash-ship:w0", expect.any(String));
    } finally {
      app.unmount();
    }
  });

  test("resolvedSend.status='completed' leaves newly typed follow-up text completely untouched", async () => {
    mocks.submit.mockRejectedValueOnce(new Error("uncertain: Send unconfirmed (cmd-99)"));
    const area = { current: null };

    const app = mount(() => {
      const draft = useDraft(area);
      const sub = useComposerSubmit({
        sessionId: "s1",
        text: draft.text,
        sendable: true,
        busy: false,
        resolvedSend: mocks.view.composer.resolvedSend,
        onSubmitStart: draft.beginSubmit,
        onSubmitCommit: draft.commitSubmit,
        onRestoreDirect: draft.restoreSubmit,
        onClearMatchingDraft: draft.clearMatchingDraft,
      });
      return { draft, sub };
    });

    try {
      let state = app.render();
      state.draft.setText("first prompt");
      state = app.render();
      state.sub.send(false);
      await flushMicrotasks();

      // User types a new follow-up while disconnected.
      mocks.view.app.connection = "disconnected";
      state = app.render();
      state.draft.setText("follow up prompt");
      state = app.render();

      // Reconnect confirms "first prompt" completed.
      mocks.view.app.connection = "ready";
      mocks.view.composer = {
        ...mocks.view.composer,
        resolvedSend: {
          id: "cmd-99",
          sessionId: "s1",
          method: "session.prompt",
          status: "completed",
          text: "first prompt",
        },
      };
      state = app.render();
      await flushMicrotasks();
      state = app.render();

      expect(state.draft.text).toBe("follow up prompt");
      expect(state.sub.recoveryItems).toHaveLength(0);
      expect(mocks.dismissSendResolution).toHaveBeenCalledWith("cmd-99");
    } finally {
      app.unmount();
    }
  });

  test("resolvedSend.status='failed' surfaces recovery and dismisses server resolution when user dismisses", async () => {
    const area = { current: null };
    const app = mount(() => {
      const draft = useDraft(area);
      const sub = useComposerSubmit({
        sessionId: "s1",
        text: draft.text,
        sendable: true,
        busy: false,
        resolvedSend: mocks.view.composer.resolvedSend,
        onSubmitStart: draft.beginSubmit,
        onSubmitCommit: draft.commitSubmit,
        onRestoreDirect: draft.restoreSubmit,
        onClearMatchingDraft: draft.clearMatchingDraft,
      });
      return { draft, sub };
    });

    try {
      mocks.view.composer = {
        ...mocks.view.composer,
        resolvedSend: {
          id: "cmd-fail",
          sessionId: "s1",
          method: "session.prompt",
          status: "failed",
          text: "lost prompt",
          error: "kernel rejected",
        },
      };
      let state = app.render();
      expect(state.sub.recoveryItems).toHaveLength(1);
      expect(state.sub.recoveryItems[0]!.text).toBe("lost prompt");
      expect(mocks.dismissSendResolution).not.toHaveBeenCalled();

      state.sub.dismissRecovery(state.sub.recoveryItems[0]!);
      state = app.render();
      expect(state.sub.recoveryItems).toHaveLength(0);
      expect(mocks.dismissSendResolution).toHaveBeenCalledWith("cmd-fail");
    } finally {
      app.unmount();
    }
  });
});

describe("draft conflict UI, pending count sync, and attachment failure gate in Composer", () => {
  test("a draft being saved is only mentioned once it takes long", async () => {
    vi.useFakeTimers();
    let saved!: (base: string) => void;
    mocks.setDraft.mockImplementation(() => new Promise<string>((resolve) => { saved = resolve; }));
    const app = mount(() => Composer({ tall: false }));
    try {
      const input = collectElements(app.render()).find((el) => el.type === ComposerInput);
      (input!.props.setText as (v: string) => void)("typing");
      app.render();
      await vi.advanceTimersByTimeAsync(400);
      expect(mocks.setDraft).toHaveBeenCalledTimes(1);
      expect(textOf(app.render())).not.toContain("Saving draft…");
      await vi.advanceTimersByTimeAsync(1900);
      expect(textOf(app.render())).not.toContain("Saving draft…");
      await vi.advanceTimersByTimeAsync(200);
      expect(textOf(app.render())).toContain("Saving draft…");
      saved("base-1");
      await vi.advanceTimersByTimeAsync(0);
      expect(textOf(app.render())).not.toContain("Saving draft…");
    } finally {
      app.unmount();
      vi.useRealTimers();
    }
  });

  test("same-session reconnect conflict shows Keep local / Use latest buttons and resolves cleanly", async () => {
    const app = mount(() => Composer({ tall: false }));
    try {
      app.render();

      // Disconnect and type offline edit.
      mocks.view.app.connection = "disconnected";
      mocks.view.composer = { ...mocks.view.composer, canSend: false, canEdit: true };
      let tree = app.render();
      expect(textOf(tree)).toContain("Offline. Draft pending. Keep this window open.");

      const inputEl = collectElements(tree).find((el) => el.type === ComposerInput);
      (inputEl!.props.setText as (v: string) => void)("my local edit");
      tree = app.render();

      // Reconnect with a conflicting server revision from another window.
      mocks.view.app.connection = "ready";
      mocks.view.composer = {
        ...mocks.view.composer,
        canSend: true,
        draftBase: "remote-base-2",
        draft: "other window edit",
      };
      tree = app.render();

      // Dedicated conflict banner shows local + server copies and does NOT fire reportSendFailure.
      expect(mocks.reportSendFailure).not.toHaveBeenCalled();
      expect(mocks.setPendingDrafts).toHaveBeenCalledWith(1);
      const fullText = textOf(tree);
      expect(fullText).toContain("Draft was edited in another window.");
      expect(fullText).toContain("my local edit");
      expect(fullText).toContain("other window edit");

      // Check beforeunload warning uses unsavedDraftCloseWarning().
      const beforeUnload = [...(windowListeners.get("beforeunload") ?? [])][0];
      expect(beforeUnload).toBeDefined();
      const evt = { preventDefault: vi.fn(), returnValue: undefined as unknown };
      beforeUnload!(evt as unknown as Event);
      expect(evt.preventDefault).toHaveBeenCalled();
      expect(evt.returnValue).toBe("Unsaved offline drafts remain.");

      // Click "Keep local copy" -> writes local edit on top of remote-base-2.
      const buttons = collectElements(tree).filter((el) => el.type === "button");
      const keepBtn = buttons.find((b) => textOf(b.props.children as ReactNode) === "Keep local copy");
      expect(keepBtn).toBeDefined();
      (keepBtn!.props.onClick as () => void)();
      await flushMicrotasks();
      tree = app.render();

      expect(mocks.setDraft).toHaveBeenCalledWith("s1", "my local edit", "remote-base-2", expect.any(String));
      expect(mocks.setPendingDrafts).toHaveBeenLastCalledWith(0);

      // Trigger another conflict and click "Use latest version".
      mocks.view.app.connection = "disconnected";
      app.render();
      const input2 = collectElements(app.render()).find((el) => el.type === ComposerInput);
      (input2!.props.setText as (v: string) => void)("stale local");
      app.render();

      mocks.view.app.connection = "ready";
      mocks.view.composer = {
        ...mocks.view.composer,
        draftBase: "remote-base-3",
        draft: "authoritative server text",
      };
      tree = app.render();
      const useServerBtn = collectElements(tree)
        .filter((el) => el.type === "button")
        .find((b) => textOf(b.props.children as ReactNode) === "Use latest version");
      expect(useServerBtn).toBeDefined();
      (useServerBtn!.props.onClick as () => void)();
      tree = app.render();

      const updatedInput = collectElements(tree).find((el) => el.type === ComposerInput);
      expect(updatedInput!.props.text).toBe("authoritative server text");
    } finally {
      app.unmount();
    }
  });

  test("attachment failure gate blocks +, drop, paste, and ComposerTarget.attachFiles while displaying failedBatch.files", () => {
    const targetRef: { current: ComposerActions | null } = { current: null };
    contextValues.set(ComposerTarget, targetRef);

    mocks.attachmentsState = {
      pending: false,
      failed: true,
      failedBatch: { files: ["report.png", "chart.png"], message: "ENOENT" },
      blocked: true,
    };

    const app = mount(() => Composer({ tall: false }));
    try {
      let tree = app.render();
      const allText = textOf(tree);
      expect(allText).toContain("Attachments unconfirmed (report.png, chart.png).");
      expect(allText).toContain("ENOENT");
      expect(allText).toContain("Discard failed batch");

      // '+' button must be disabled while failed === true.
      const plusBtn = collectElements(tree).find((el) => el.type === "button" && el.props.className === "plus");
      expect(plusBtn?.props.disabled).toBe(true);

      // onDrop must be blocked while failed === true.
      const dropZone = collectElements(tree).find((el) => typeof el.props.onDrop === "function");
      const preventDefault = vi.fn();
      (dropZone!.props.onDrop as (e: unknown) => void)({
        preventDefault,
        dataTransfer: { files: [{ name: "extra.png" }] },
      });
      expect(preventDefault).toHaveBeenCalled();
      expect(mocks.attachImages).not.toHaveBeenCalled();

      // ComposerTarget.attachFiles must be blocked while failed === true.
      targetRef.current!.attachFiles();
      expect(mocks.attachFiles).not.toHaveBeenCalled();

      // ComposerInput onPaste must be blocked while failed === true and report feedback.
      const onAttachBlocked = vi.fn();
      const inputHost = mount(
        () =>
          ComposerInput({
            area: { current: null },
            text: "",
            canSend: true,
            canEdit: true,
            failed: true,
            stacked: false,
            expanded: false,
            setText: vi.fn(),
            setCursor: vi.fn(),
            reopen: vi.fn(),
            dismiss: vi.fn(),
            attachImages: mocks.attachImages,
            onAttachBlocked,
            onKeyDown: vi.fn(),
          }) as ReactElement,
      );
      try {
        const inputEl = inputHost.render();
        const textarea = collectElements(inputEl).find((el) => el.type === "textarea");
        const pastePrevent = vi.fn();
        (textarea!.props.onPaste as (e: unknown) => void)({
          preventDefault: pastePrevent,
          clipboardData: { files: [{ name: "clip.png" }] },
        });
        expect(pastePrevent).toHaveBeenCalled();
        expect(mocks.attachImages).not.toHaveBeenCalled();
        expect(onAttachBlocked).toHaveBeenCalledWith("failed");
      } finally {
        inputHost.unmount();
      }

      // Clicking Discard failed batch calls dismissFailure().
      const discardBtn = collectElements(tree)
        .filter((el) => el.type === "button")
        .find((b) => textOf(b.props.children as ReactNode) === "Discard failed batch");
      expect(discardBtn).toBeDefined();
      (discardBtn!.props.onClick as () => void)();
      expect(mocks.dismissFailure).toHaveBeenCalledTimes(1);
    } finally {
      app.unmount();
    }
  });

  test("offline/unsendable state disables detach X buttons and surfaces offline feedback on drop/paste", () => {
    mocks.view.app.connection = "disconnected";
    mocks.view.composer = {
      ...mocks.view.composer,
      canSend: false,
      canEdit: true,
      attachments: [{ id: "img-1", name: "photo.png", kind: "image" }],
    };

    const app = mount(() => Composer({ tall: false }));
    try {
      let tree = app.render();

      // Detach X button must be disabled when !canSend.
      const detachBtn = collectElements(tree).find(
        (el) => el.type === "button" && el.props["aria-label"] === "Detach photo.png",
      );
      expect(detachBtn?.props.disabled).toBe(true);

      // Dropping files while offline shows offline feedback instead of silently swallowing.
      const dropZone = collectElements(tree).find((el) => typeof el.props.onDrop === "function");
      (dropZone!.props.onDrop as (e: unknown) => void)({
        preventDefault: vi.fn(),
        dataTransfer: { files: [{ name: "offline.png" }] },
      });
      tree = app.render();
      expect(mocks.attachImages).not.toHaveBeenCalled();
      expect(textOf(tree)).toContain("Offline or busy; cannot attach files right now.");
    } finally {
      app.unmount();
    }
  });
});
