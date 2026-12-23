import { afterEach, beforeEach, expect, test, vi } from "vitest";

const state = vi.hoisted(() => ({ currentSession: "s" }));
const mocks = vi.hoisted(() => ({
  attachImages: vi.fn<(...args: unknown[]) => Promise<void>>(),
  attachFiles: vi.fn<(...args: unknown[]) => Promise<string[]>>(),
  attachDropped: vi.fn<(...args: unknown[]) => Promise<boolean>>(),
  reportFailure: vi.fn(),
}));

type EffectCleanup = (() => void) | void;
type HookHost = {
  refs: Array<{ current: unknown }>;
  states: unknown[];
  effects: Array<{ deps?: unknown[]; cleanup?: EffectCleanup }>;
  refIdx: number;
  stateIdx: number;
  effectIdx: number;
  dirty: boolean;
};

let activeHost: HookHost | null = null;

function createHost(): HookHost {
  return { refs: [], states: [], effects: [], refIdx: 0, stateIdx: 0, effectIdx: 0, dirty: false };
}

function depsChanged(prev?: unknown[], next?: unknown[]): boolean {
  if (!prev || !next || prev.length !== next.length) return true;
  return prev.some((v, i) => !Object.is(v, next[i]));
}

vi.mock("react", () => ({
  useRef: (initial: unknown) => {
    const h = activeHost!;
    const i = h.refIdx++;
    if (!(i in h.refs)) h.refs[i] = { current: initial };
    return h.refs[i];
  },
  useState: (initial: unknown) => {
    const h = activeHost!;
    const i = h.stateIdx++;
    if (!(i in h.states)) {
      h.states[i] = typeof initial === "function" ? (initial as () => unknown)() : initial;
    }
    const set = (next: unknown) => {
      const value = typeof next === "function" ? (next as (prev: unknown) => unknown)(h.states[i]) : next;
      if (!Object.is(h.states[i], value)) {
        h.states[i] = value;
        h.dirty = true;
      }
    };
    return [h.states[i], set];
  },
  useLayoutEffect: (fn: () => EffectCleanup, deps?: unknown[]) => {
    const h = activeHost!;
    const i = h.effectIdx++;
    const prev = h.effects[i];
    if (!prev || depsChanged(prev.deps, deps)) {
      prev?.cleanup?.();
      const cleanup = fn();
      h.effects[i] = { deps, cleanup };
    }
  },
}));

vi.mock("./store", () => ({
  getState: () => ({ current: state.currentSession ? { id: state.currentSession } : undefined }),
}));
vi.mock("./locales", () => ({
  messages: {
    attachedTooMuch: (mb: string) => `attachments exceed ${mb} MiB`,
  },
}));
vi.mock("./actions", () => ({ reportFailure: mocks.reportFailure }));
vi.mock("./mygo", () => ({
  Versta: {
    attachImages: mocks.attachImages,
    attachFiles: mocks.attachFiles,
    attachDropped: mocks.attachDropped,
  },
}));

import { maxFailedSessions, useAttachments } from "./components/dock/useAttachments";

function mountAttachments(initialSession: string, mention: (paths: string[]) => void = () => {}) {
  const host = createHost();
  let currentSession = initialSession;
  state.currentSession = initialSession;

  function render(nextSession = currentSession) {
    currentSession = nextSession;
    state.currentSession = nextSession;
    let result!: ReturnType<typeof useAttachments>;
    let guard = 0;
    do {
      host.dirty = false;
      activeHost = host;
      host.refIdx = 0;
      host.stateIdx = 0;
      host.effectIdx = 0;
      try {
        result = useAttachments(currentSession, mention);
      } finally {
        activeHost = null;
      }
      if (++guard > 10) throw new Error("too many synchronous renders");
    } while (host.dirty);
    return result;
  }

  function unmount() {
    for (const eff of host.effects) eff?.cleanup?.();
    host.effects.length = 0;
  }

  return { render, unmount };
}

type FakeReader = {
  result: string | null;
  error: Error | null;
  onload?: (e: ProgressEvent<FileReader>) => void;
  onerror?: (e: ProgressEvent<FileReader>) => void;
  onabort?: (e: ProgressEvent<FileReader>) => void;
  onloadend?: (e: ProgressEvent<FileReader>) => void;
  readAsDataURL: () => void;
  abort: () => void;
};

let readers: FakeReader[] = [];

beforeEach(() => {
  readers = [];
  mocks.attachImages.mockReset().mockResolvedValue(undefined);
  mocks.attachFiles.mockReset().mockResolvedValue([]);
  mocks.attachDropped.mockReset().mockResolvedValue(false);
  mocks.reportFailure.mockReset();
  vi.stubGlobal(
    "FileReader",
    class {
      result: string | null = null;
      error: Error | null = null;
      onload?: (e: ProgressEvent<FileReader>) => void;
      onerror?: (e: ProgressEvent<FileReader>) => void;
      onabort?: (e: ProgressEvent<FileReader>) => void;
      onloadend?: (e: ProgressEvent<FileReader>) => void;
      readAsDataURL() {
        readers.push(this);
      }
      abort() {
        this.onabort?.({} as ProgressEvent<FileReader>);
        this.onloadend?.({} as ProgressEvent<FileReader>);
      }
    },
  );
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function makeFiles(names: string[], size = 1): File[] {
  return names.map((name) => ({ name, size }) as File);
}

async function flushMicrotasks(count = 5) {
  for (let i = 0; i < count; i++) await Promise.resolve();
}

test("blocks send until ordered batch commits; out-of-order reads keep selection order; failed reads never attach a subset", async () => {
  const app = mountAttachments("s-ordered");
  try {
    let hook = app.render("s-ordered");
    const files = makeFiles(["a.png", "b.png"]);
    const done = hook.attachImages(files);
    expect(hook.blocked()).toBe(true);
    expect(app.render("s-ordered").pending).toBe(true);

    // Finish reading b.png before a.png; payload must still preserve selection order ["a.png", "b.png"].
    for (const i of [1, 0]) {
      readers[i].result = `data:image/png;base64,data${i}`;
      readers[i].onload?.({} as ProgressEvent<FileReader>);
      readers[i].onloadend?.({} as ProgressEvent<FileReader>);
    }
    await done;

    expect(mocks.attachImages).toHaveBeenCalledWith("s-ordered", ["a.png", "b.png"], ["data0", "data1"]);
    hook = app.render("s-ordered");
    expect(hook.pending).toBe(false);
    expect(hook.blocked()).toBe(false);
    expect(hook.failed).toBe(false);
    expect(hook.failedBatch).toBeNull();

    // Now fail a read: Versta.attachImages must NOT be called with a partial subset.
    const failedWork = hook.attachImages(files);
    readers[2].error = new Error("ENOENT");
    readers[2].onerror?.({} as ProgressEvent<FileReader>);
    readers[2].onloadend?.({} as ProgressEvent<FileReader>);
    await failedWork;

    expect(mocks.reportFailure).toHaveBeenCalledTimes(1);
    expect(mocks.attachImages).toHaveBeenCalledTimes(1);
    hook = app.render("s-ordered");
    expect(hook.failed).toBe(true);
    expect(hook.blocked()).toBe(true);
    expect(hook.failedBatch).toEqual({ files: ["a.png", "b.png"], message: "ENOENT" });

    hook.dismissFailure();
    hook = app.render("s-ordered");
    expect(hook.failed).toBe(false);
    expect(hook.failedBatch).toBeNull();
    expect(hook.blocked()).toBe(false);
  } finally {
    app.unmount();
  }
});

test("refuses new enqueue while failed === true until dismissFailure() clears gate and metadata", async () => {
  mocks.attachImages.mockRejectedValueOnce(new Error("draft_conflict"));
  const app = mountAttachments("s-gate");
  try {
    let hook = app.render("s-gate");
    const first = hook.attachImages(makeFiles(["bad.png"]));
    readers[0].result = "data:,bad";
    readers[0].onload?.({} as ProgressEvent<FileReader>);
    await first;

    hook = app.render("s-gate");
    expect(hook.failed).toBe(true);
    expect(hook.blocked()).toBe(true);
    expect(hook.failedBatch).toEqual({ files: ["bad.png"], message: "draft_conflict" });

    // Refuses attachImages AND attachFiles while failed === true.
    const refusedImages = hook.attachImages(makeFiles(["next.png"]));
    const refusedFiles = hook.attachFiles();
    expect(refusedImages).toBeUndefined();
    expect(refusedFiles).toBeUndefined();
    expect(readers).toHaveLength(1);
    expect(mocks.attachImages).toHaveBeenCalledTimes(1);
    expect(mocks.attachFiles).not.toHaveBeenCalled();

    // After explicit dismissFailure(), gate and metadata clear and new batches succeed.
    hook.dismissFailure();
    hook = app.render("s-gate");
    expect(hook.failed).toBe(false);
    expect(hook.failedBatch).toBeNull();
    expect(hook.blocked()).toBe(false);

    const second = hook.attachImages(makeFiles(["ok.png"]));
    expect(second).toBeDefined();
    readers[1].result = "data:,ok";
    readers[1].onload?.({} as ProgressEvent<FileReader>);
    await second;
    expect(mocks.attachImages).toHaveBeenCalledTimes(2);
    expect(mocks.attachImages).toHaveBeenLastCalledWith("s-gate", ["ok.png"], ["ok"]);
  } finally {
    app.unmount();
  }
});

test("session switch during in-flight failing Go batch (A -> B -> A) preserves failure gate and metadata on A", async () => {
  let rejectGo!: (err: Error) => void;
  mocks.attachImages.mockImplementationOnce(
    () =>
      new Promise<void>((_, reject) => {
        rejectGo = reject;
      }),
  );

  const app = mountAttachments("session-A");
  try {
    let hook = app.render("session-A");
    const workA = hook.attachImages(makeFiles(["report.png", "chart.png"]));
    expect(hook.blocked()).toBe(true);

    // Finish client-side FileReader so Versta.attachImages("session-A", ...) is in flight.
    readers[0].result = "data:,r1";
    readers[0].onload?.({} as ProgressEvent<FileReader>);
    readers[0].onloadend?.({} as ProgressEvent<FileReader>);
    readers[1].result = "data:,r2";
    readers[1].onload?.({} as ProgressEvent<FileReader>);
    readers[1].onloadend?.({} as ProgressEvent<FileReader>);
    await flushMicrotasks();
    expect(mocks.attachImages).toHaveBeenCalledWith("session-A", ["report.png", "chart.png"], ["r1", "r2"]);

    // User switches to session B BEFORE Go rejects.
    hook = app.render("session-B");
    expect(hook.failed).toBe(false);
    expect(hook.blocked()).toBe(false);

    // Go rejects session A's batch while user is viewing session B.
    rejectGo(new Error("permission denied"));
    await workA;

    // Session B remains unaffected.
    hook = app.render("session-B");
    expect(hook.failed).toBe(false);
    expect(hook.failedBatch).toBeNull();
    expect(hook.blocked()).toBe(false);

    // Switching back to session A surfaces the failure gate and exact metadata.
    hook = app.render("session-A");
    expect(hook.failed).toBe(true);
    expect(hook.blocked()).toBe(true);
    expect(hook.failedBatch).toEqual({
      files: ["report.png", "chart.png"],
      message: "permission denied",
    });
    // New enqueue on A is refused until dismissed.
    expect(hook.attachImages(makeFiles(["more.png"]))).toBeUndefined();

    hook.dismissFailure();
    hook = app.render("session-A");
    expect(hook.failed).toBe(false);
    expect(hook.blocked()).toBe(false);
  } finally {
    app.unmount();
  }
});

test("unmount/session switch during client-side FileReader aborts cleanly without triggering failure gate", async () => {
  const app = mountAttachments("s-abort-A");
  try {
    let hook = app.render("s-abort-A");
    const work = hook.attachImages(makeFiles(["pending.png"]));
    expect(readers).toHaveLength(1);

    // Switch away before FileReader finishes (Go was never invoked).
    app.render("s-abort-B");
    await work;

    // Switching back to A must NOT show a false failure gate.
    hook = app.render("s-abort-A");
    expect(hook.failed).toBe(false);
    expect(hook.failedBatch).toBeNull();
    expect(hook.blocked()).toBe(false);
    expect(mocks.attachImages).not.toHaveBeenCalled();
    expect(mocks.reportFailure).not.toHaveBeenCalled();
  } finally {
    app.unmount();
  }
});

test("consecutive batches serialize in order and abort queued batch if first fails; blocked stays true until ACK", async () => {
  let ack1!: () => void;
  let ack2!: () => void;
  mocks.attachImages
    .mockImplementationOnce(() => new Promise<void>((resolve) => { ack1 = resolve; }))
    .mockImplementationOnce(() => new Promise<void>((resolve) => { ack2 = resolve; }));

  const app = mountAttachments("s-seq");
  try {
    let hook = app.render("s-seq");
    const b1 = hook.attachImages(makeFiles(["1.png"]));
    const b2 = hook.attachImages(makeFiles(["2.png"]));

    // Only batch 1 starts reading while batch 2 waits in the queue.
    expect(readers).toHaveLength(1);
    expect(hook.blocked()).toBe(true);

    readers[0].result = "data:,one";
    readers[0].onload?.({} as ProgressEvent<FileReader>);
    await flushMicrotasks();
    expect(mocks.attachImages).toHaveBeenCalledTimes(1);
    // Still blocked until backend ACK!
    expect(hook.blocked()).toBe(true);

    ack1();
    await b1;
    // Batch 2 is now running, so still blocked!
    expect(hook.blocked()).toBe(true);
    expect(readers).toHaveLength(2);

    readers[1].result = "data:,two";
    readers[1].onload?.({} as ProgressEvent<FileReader>);
    await flushMicrotasks();
    expect(mocks.attachImages).toHaveBeenCalledTimes(2);
    expect(mocks.attachImages).toHaveBeenLastCalledWith("s-seq", ["2.png"], ["two"]);
    expect(hook.blocked()).toBe(true);

    ack2();
    await b2;
    expect(hook.blocked()).toBe(false);

    // Now test consecutive batches where the first fails: queued second batch MUST NOT run.
    mocks.attachImages.mockRejectedValueOnce(new Error("disk full"));
    const b3 = hook.attachImages(makeFiles(["3.png"]));
    const b4 = hook.attachImages(makeFiles(["4.png"]));
    readers[2].result = "data:,three";
    readers[2].onload?.({} as ProgressEvent<FileReader>);
    await Promise.all([b3, b4]);

    expect(mocks.attachImages).toHaveBeenCalledTimes(3);
    expect(readers).toHaveLength(3); // 4.png was never even read
    hook = app.render("s-seq");
    expect(hook.failed).toBe(true);
    expect(hook.blocked()).toBe(true);
    expect(hook.failedBatch).toEqual({ files: ["3.png"], message: "disk full" });

    hook.dismissFailure();
  } finally {
    app.unmount();
  }
});

test("enforces 10 MiB limit (+1 byte fails gate) and caps retained failedSessions at maxFailedSessions", async () => {
  const app = mountAttachments("s-size");
  try {
    let hook = app.render("s-size");
    const exact10MiB = hook.attachImages(makeFiles(["exact.bin"], 10 << 20));
    readers[0].result = "data:,ok";
    readers[0].onload?.({} as ProgressEvent<FileReader>);
    await exact10MiB;
    expect(mocks.attachImages).toHaveBeenCalledTimes(1);
    expect(app.render("s-size").failed).toBe(false);

    // 10 MiB + 1 byte fails before reading and enables the failure gate.
    const over10MiB = hook.attachImages(makeFiles(["over.bin"], (10 << 20) + 1));
    await over10MiB;
    hook = app.render("s-size");
    expect(hook.failed).toBe(true);
    expect(hook.blocked()).toBe(true);
    expect(hook.failedBatch).toEqual({ files: ["over.bin"], message: "attachments exceed 10 MiB" });
    hook.dismissFailure();

    // Fill beyond maxFailedSessions (64) and verify oldest entries are pruned.
    const total = maxFailedSessions + 6;
    for (let i = 0; i < total; i++) {
      const sid = `s-cap-${i}`;
      const h = app.render(sid);
      await h.attachImages(makeFiles([`big-${i}.bin`], (10 << 20) + 1));
    }

    // Oldest entry (s-cap-0) was evicted; newest entry is still retained.
    expect(app.render("s-cap-0").failed).toBe(false);
    const newest = app.render(`s-cap-${total - 1}`);
    expect(newest.failed).toBe(true);
    expect(newest.failedBatch?.files).toEqual([`big-${total - 1}.bin`]);

    // Clean up retained cap entries so no state lingers.
    for (let i = 0; i < total; i++) {
      app.render(`s-cap-${i}`).dismissFailure();
    }
  } finally {
    app.unmount();
  }
});

test("A -> B -> A before in-flight Go call rejects updates active session A immediately", async () => {
  let rejectGo!: (err: Error) => void;
  mocks.attachFiles.mockImplementationOnce(
    () =>
      new Promise<string[]>((_, reject) => {
        rejectGo = reject;
      }),
  );

  const app = mountAttachments("s-live-A");
  try {
    let hook = app.render("s-live-A");
    const work = hook.attachFiles();
    await flushMicrotasks();
    expect(mocks.attachFiles).toHaveBeenCalledWith("s-live-A");

    // Switch A -> B -> A while attachFiles("s-live-A") is still in flight.
    app.render("s-live-B");
    hook = app.render("s-live-A");
    expect(hook.failed).toBe(false);

    // Now Go rejects while user is back on A.
    rejectGo(new Error("missing file"));
    await work;

    hook = app.render("s-live-A");
    expect(hook.failed).toBe(true);
    expect(hook.blocked()).toBe(true);
    expect(hook.failedBatch).toEqual({ files: [], message: "missing file" });
    expect(mocks.reportFailure).toHaveBeenCalledTimes(1);

    hook.dismissFailure();
  } finally {
    app.unmount();
  }
});

test("a dropped video or large file is attached by its path, not read", async () => {
  const app = mountAttachments("s-video");
  try {
    mocks.attachDropped.mockResolvedValue(true);
    await app.render("s-video").attachImages(makeFiles(["clip.mov"], (10 << 20) + 1));
    expect(mocks.attachDropped).toHaveBeenCalledWith("s-video", ["clip.mov"]);
    expect(readers.length).toBe(0);
    expect(mocks.attachImages).not.toHaveBeenCalled();
    expect(app.render("s-video").failed).toBe(false);
  } finally {
    app.unmount();
  }
});
