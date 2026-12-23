import { expect, test, vi } from "vitest";
import { draftWrites, type DraftWrite } from "./components/dock/draftWrites";

test("a send owns queued successors but never another window's identical edit", async () => {
  const q = draftWrites(async (_id, text) => text + ":own", vi.fn());
  q.open("s", "base", "");
  q.save("s", "A");
  q.save("s", "AB");
  const owns = q.capture("s");
  await Promise.resolve();
  await Promise.resolve();
  expect(q.status("s")).toBe("idle");
  expect(owns()).toBe(true);
  q.reconcile("s", "AB:other", "AB");
  expect(owns()).toBe(false);
});

test("server conflict requires a refreshed snapshot before resolution", async () => {
  const q = draftWrites(async () => { throw Error("draft_conflict"); }, vi.fn());
  q.open("s", "base", "old");
  q.save("s", "local");
  await Promise.resolve();
  expect(q.resolveConflictUseServer("s")).toBeUndefined();
  expect(q.resolveConflictKeepLocal("s")).toBeUndefined();
  q.reconcile("s", "new", "foreign");
  expect(q.resolveConflictUseServer("s")).toBe("foreign");
});

function rev(text: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h.toString(16).padStart(8, "0");
}

function makeBase(text: string, writeID: string): string {
  return writeID ? `${rev(text)}:${writeID}` : rev(text);
}

function createFakeServer() {
  const texts = new Map<string, string>();
  const revisions = new Map<string, string>();

  function snapshot(id: string) {
    const text = texts.get(id) ?? "";
    const token = revisions.get(id) ?? "";
    return { text, base: makeBase(text, token) };
  }

  function commit(id: string, text: string, expected: string, writeID: string): string {
    const { text: oldText, base: current } = snapshot(id);
    if (expected !== "" && current !== expected && (!writeID || current !== makeBase(text, writeID))) {
      throw new Error(`draft_conflict (server=${oldText})`);
    }
    if (writeID) revisions.set(id, writeID);
    else revisions.delete(id);
    if (text === "") texts.delete(id);
    else texts.set(id, text);
    return makeBase(text, writeID);
  }

  return { snapshot, commit };
}

async function flushMicrotasks(count = 4) {
  for (let i = 0; i < count; i++) await Promise.resolve();
}

test("coalesces edits while in flight and allocates a new writeID for successor clear", async () => {
  const finishes: Array<(value: string) => void> = [];
  const write = vi.fn<DraftWrite>(
    () =>
      new Promise<string>((resolve) => {
        finishes.push(resolve);
      }),
  );
  const q = draftWrites(write, vi.fn());
  q.open("a", "old", "");
  q.save("a", "1");
  q.save("a", "12");
  q.save("a", "");

  expect(write).toHaveBeenCalledTimes(1);
  const firstWriteID = write.mock.calls[0][3];
  expect(write).toHaveBeenLastCalledWith("a", "1", "old", firstWriteID);
  expect(q.status("a")).toBe("pending");
  expect(q.pendingCount()).toBe(1);

  finishes[0](makeBase("1", firstWriteID));
  await flushMicrotasks();

  expect(write).toHaveBeenCalledTimes(2);
  const secondWriteID = write.mock.calls[1][3];
  expect(secondWriteID).not.toBe(firstWriteID);
  expect(write).toHaveBeenLastCalledWith("a", "", makeBase("1", firstWriteID), secondWriteID);

  finishes[1](makeBase("", secondWriteID));
  await flushMicrotasks();

  expect(q.status("a")).toBe("idle");
  expect(q.pendingCount()).toBe(0);
  expect(q.hasPending()).toBe(false);
});

test("reuses the exact same writeID on retry, then uses a new writeID on successor write", async () => {
  vi.useFakeTimers();
  try {
    let attempts = 0;
    const write = vi.fn(async (_id: string, text: string, _base: string, writeID: string) => {
      attempts++;
      if (attempts === 1) throw new Error("temporary db lock");
      return makeBase(text, writeID);
    });
    const failed = vi.fn();
    const q = draftWrites(write, failed);
    q.open("a", "b0", "");
    q.save("a", "first");
    q.save("a", "second");

    await flushMicrotasks();
    expect(write).toHaveBeenCalledTimes(1);
    expect(q.status("a")).toBe("retrying");

    await vi.advanceTimersByTimeAsync(500);
    await flushMicrotasks();

    expect(write).toHaveBeenCalledTimes(3);
    const [call1, call2, call3] = write.mock.calls;
    // Retry of interrupted first write keeps same text, base, and writeID.
    expect(call2).toEqual(["a", "first", "b0", call1[3]]);
    // Successor write uses confirmed base and a fresh writeID.
    expect(call3[0]).toBe("a");
    expect(call3[1]).toBe("second");
    expect(call3[2]).toBe(makeBase("first", call1[3]));
    expect(call3[3]).not.toBe(call1[3]);
    expect(q.status("a")).toBe("idle");
    expect(failed).not.toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
  }
});

test("lost ack after disk persist -> send -> reconnect snapshot confirms flight and chains clear", async () => {
  const server = createFakeServer();
  let dropFirstAck = true;
  let rejectFirst!: (err: Error) => void;
  const write = vi.fn(async (id: string, text: string, base: string, writeID: string) => {
    const next = server.commit(id, text, base, writeID);
    if (dropFirstAck) {
      dropFirstAck = false;
      return new Promise<string>((_, reject) => {
        rejectFirst = reject;
      });
    }
    return next;
  });
  const failed = vi.fn();
  const q = draftWrites(write, failed);

  const initial = server.snapshot("a");
  q.open("a", initial.base, initial.text);
  q.save("a", "sent message");
  // User sends while first write's ack is lost; clear intent queued.
  q.clearIfUnchanged("a", "sent message");
  rejectFirst(new Error("connection dropped"));
  q.ready(false);
  await flushMicrotasks();

  // Disk already persisted "sent message" with our writeID.
  const persisted = server.snapshot("a");
  expect(persisted.text).toBe("sent message");

  // Reconnect delivers server snapshot proving our flight landed.
  expect(q.reconcile("a", persisted.base, persisted.text)).toBe("");
  expect(q.status("a")).toBe("pending");
  expect(q.conflict("a")).toBeNull();

  // Coming back online chains the "" clear with a new writeID against persisted.base.
  q.ready(true);
  await flushMicrotasks();

  expect(failed).not.toHaveBeenCalled();
  expect(write).toHaveBeenCalledTimes(2);
  expect(write.mock.calls[1][1]).toBe("");
  expect(write.mock.calls[1][2]).toBe(persisted.base);
  expect(write.mock.calls[1][3]).not.toBe(write.mock.calls[0][3]);

  // Reopening never resurrects the sent text.
  const after = server.snapshot("a");
  expect(after.text).toBe("");
  expect(q.open("a", after.base, after.text)).toBe("");
  expect(q.status("a")).toBe("idle");
});

test("same-content third-party write without matching writeID enters conflict and never blind-clears", async () => {
  const server = createFakeServer();
  let rejectFirst!: (err: Error) => void;
  const write = vi.fn(
    () =>
      new Promise<string>((_, reject) => {
        rejectFirst = reject;
      }),
  );
  const failed = vi.fn();
  const q = draftWrites(write, failed);

  const initial = server.snapshot("a");
  q.open("a", initial.base, initial.text);
  q.save("a", "same content");
  // Flight never reached disk; connection dropped, then user cleared locally.
  rejectFirst(new Error("Not connected"));
  q.save("a", "");
  q.ready(false);
  await flushMicrotasks();

  // Another window independently wrote the exact same text with a different writeID.
  const thirdPartyBase = server.commit("a", "same content", initial.base, "other-window-write-id");
  const snap = server.snapshot("a");
  expect(snap.base).toBe(thirdPartyBase);
  expect(snap.text).toBe("same content");

  // Reconnect snapshot reconciliation MUST enter conflict, never blind-clear!
  expect(q.reconcile("a", snap.base, snap.text)).toBe("");
  expect(q.status("a")).toBe("conflict");
  expect(q.conflict("a")).toEqual({
    localText: "",
    serverText: "same content",
    serverBase: thirdPartyBase,
  });

  // Even after coming back online, no overwrite/clear write is issued.
  q.ready(true);
  await flushMicrotasks();
  expect(write).toHaveBeenCalledTimes(1);
  expect(server.snapshot("a").text).toBe("same content");

  // Same check when third-party write had NO writeID (raw content hash only).
  const q2 = draftWrites(write, vi.fn());
  q2.open("b", makeBase("", ""), "");
  q2.save("b", "same content");
  rejectFirst(new Error("Not connected"));
  q2.save("b", "");
  q2.ready(false);
  await flushMicrotasks();

  const rawHashBase = makeBase("same content", "");
  q2.reconcile("b", rawHashBase, "same content");
  expect(q2.status("b")).toBe("conflict");
  expect(q2.conflict("b")).toEqual({
    localText: "",
    serverText: "same content",
    serverBase: rawHashBase,
  });
});

test("conflict resolution supports keeping local copy or adopting server copy", async () => {
  const server = createFakeServer();
  const write = vi.fn(async (id: string, text: string, base: string, writeID: string) =>
    server.commit(id, text, base, writeID),
  );
  const failed = vi.fn();
  const states: string[] = [];
  const q = draftWrites(write, failed);
  const unsub = q.subscribe(() => states.push(`${q.status("a")}:${q.pendingCount()}`));

  const b0 = server.snapshot("a");
  q.ready(false);
  q.open("a", b0.base, b0.text);
  q.save("a", "local edit");

  // Third-party change while offline.
  const b1 = server.commit("a", "other window", b0.base, "other-id");
  expect(q.open("a", b1, "other window")).toBe("local edit");
  expect(q.status("a")).toBe("conflict");
  expect(q.conflict("a")).toEqual({
    localText: "local edit",
    serverText: "other window",
    serverBase: b1,
  });

  // Ready(true) does NOT overwrite server while conflicted.
  q.ready(true);
  await flushMicrotasks();
  expect(write).not.toHaveBeenCalled();

  // Further local typing while conflicted updates conflict.localText without overwriting server.
  q.save("a", "local edit v2");
  expect(q.conflict("a")?.localText).toBe("local edit v2");
  expect(write).not.toHaveBeenCalled();

  // Keep local writes against the updated serverBase with a fresh writeID.
  expect(q.resolveConflictKeepLocal("a")).toBe("local edit v2");
  await flushMicrotasks();
  expect(write).toHaveBeenCalledTimes(1);
  expect(write.mock.calls[0][1]).toBe("local edit v2");
  expect(write.mock.calls[0][2]).toBe(b1);
  expect(q.status("a")).toBe("idle");
  expect(q.conflict("a")).toBeNull();
  expect(server.snapshot("a").text).toBe("local edit v2");

  // Now test resolveConflictUseServer on session "b".
  const sb0 = server.snapshot("b");
  q.ready(false);
  q.open("b", sb0.base, sb0.text);
  q.save("b", "discard me");
  const sb1 = server.commit("b", "keep server", sb0.base, "other-id-2");
  q.reconcile("b", sb1, "keep server");
  expect(q.status("b")).toBe("conflict");

  expect(q.resolveConflictUseServer("b")).toBe("keep server");
  expect(q.status("b")).toBe("idle");
  expect(q.conflict("b")).toBeNull();
  expect(q.pendingCount()).toBe(0);

  // Next edit on "b" uses adopted sb1 cleanly.
  q.ready(true);
  q.save("b", "keep server + more");
  await flushMicrotasks();
  expect(server.snapshot("b").text).toBe("keep server + more");
  expect(states.length).toBeGreaterThan(0);
  unsub();
});

test("late ack after session switch (A -> B -> A) and duplicate ack idempotency", async () => {
  let resolveA!: (base: string) => void;
  let resolveB!: (base: string) => void;
  const write = vi.fn<DraftWrite>((id: string) => {
    return new Promise<string>((resolve) => {
      if (id === "a") resolveA = resolve;
      else resolveB = resolve;
    });
  });
  const failed = vi.fn();
  const q = draftWrites(write, failed);

  q.open("a", "base-a0", "");
  q.save("a", "draft A");
  const writeIDA = write.mock.calls[0][3];
  const baseA1 = makeBase("draft A", writeIDA);

  // Switch to B while A's write is still in flight.
  expect(q.open("b", "base-b0", "from B")).toBe("from B");
  q.save("b", "draft B");
  const writeIDB = write.mock.calls[1][3];
  const baseB1 = makeBase("draft B", writeIDB);

  // Late ack for A arrives while viewing B.
  resolveA(baseA1);
  // Duplicate resolve attempt (noop in Promise, plus reconcile with same snapshot).
  resolveA(baseA1);
  await flushMicrotasks();
  expect(q.status("a")).toBe("idle");
  expect(q.status("b")).toBe("pending");

  // Switch back to A: server has baseA1 / "draft A".
  expect(q.open("a", baseA1, "draft A")).toBe("draft A");
  // Duplicate snapshot reconcile is idempotent and does not trigger writes.
  expect(q.reconcile("a", baseA1, "draft A")).toBe("draft A");
  expect(write).toHaveBeenCalledTimes(2);

  // B completes independently.
  resolveB(baseB1);
  await flushMicrotasks();
  expect(q.status("b")).toBe("idle");
  expect(q.pendingCount()).toBe(0);
  expect(failed).not.toHaveBeenCalled();

  // Also test late ack arriving AFTER reconcile already confirmed the flight.
  let resolveLate!: (base: string) => void;
  let resolveClear!: (base: string) => void;
  const write2 = vi.fn<DraftWrite>((_id: string, text: string) => {
    return new Promise<string>((resolve) => {
      if (text === "draft A2") resolveLate = resolve;
      else resolveClear = resolve;
    });
  });
  const q2 = draftWrites(write2, failed);
  q2.open("a", baseA1, "draft A");
  q2.save("a", "draft A2");
  const wid2 = write2.mock.calls[0][3];
  const baseA2 = makeBase("draft A2", wid2);
  q2.save("a", "");

  // Snapshot confirms wid2 before the hanging RPC resolves!
  q2.reconcile("a", baseA2, "draft A2");
  expect(write2).toHaveBeenCalledTimes(2);
  expect(write2.mock.calls[1][1]).toBe("");
  expect(write2.mock.calls[1][2]).toBe(baseA2);

  // Late ack for superseded wid2 must be completely ignored.
  resolveLate(baseA2);
  await flushMicrotasks();
  expect(q2.status("a")).toBe("pending");

  resolveClear(makeBase("", write2.mock.calls[1][3]));
  await flushMicrotasks();
  expect(q2.status("a")).toBe("idle");
});

test("disconnect error arriving BEFORE ready(false) does not burn retries and saves cleanly on ready(true)", async () => {
  vi.useFakeTimers();
  try {
    let failDisconnect = true;
    const write = vi.fn(async (_id: string, text: string, _base: string, writeID: string) => {
      if (failDisconnect) throw new Error("Not connected");
      return makeBase(text, writeID);
    });
    const failed = vi.fn();
    const q = draftWrites(write, failed);
    q.open("a", "b0", "");

    // Simulate 5 disconnect-before-ready(false) races in a row (must never burn attempts).
    for (let i = 0; i < 5; i++) {
      if (i === 0) q.save("a", "offline note");
      else q.ready(true);
      await flushMicrotasks();
      // Notice ready(false) arrives 30ms AFTER the bridge rejection!
      await vi.advanceTimersByTimeAsync(30);
      q.ready(false);
      expect(q.status("a")).toBe("pending");
      expect(failed).not.toHaveBeenCalled();
    }

    // All 5 attempts reused the exact same writeID and never tripped the 3-attempt cap.
    const firstID = write.mock.calls[0][3];
    for (const call of write.mock.calls) {
      expect(call[3]).toBe(firstID);
    }

    // Reconnect succeeds cleanly on ready(true).
    failDisconnect = false;
    q.ready(true);
    await flushMicrotasks();
    expect(q.status("a")).toBe("idle");
    expect(q.pendingCount()).toBe(0);
    expect(failed).not.toHaveBeenCalled();
  } finally {
    vi.useRealTimers();
  }
});

test("consecutive non-network failures stop at 3 attempts per session and preserve copyable local text", async () => {
  vi.useFakeTimers();
  try {
    let failA = true;
    const write = vi.fn(async (id: string, text: string, _base: string, writeID: string) => {
      if (id === "a" && failA) throw new Error("sqlite busy");
      return makeBase(text, writeID);
    });
    const failed = vi.fn();
    const q = draftWrites(write, failed);

    q.open("a", "base-a", "");
    q.open("b", "base-b", "");
    q.save("a", "unsaved copy A");
    q.save("b", "saved copy B");

    await vi.runAllTimersAsync();

    // 3 attempts for "a" + 1 attempt for "b" = 4 total calls.
    expect(write).toHaveBeenCalledTimes(4);
    const aCalls = write.mock.calls.filter((c) => c[0] === "a");
    expect(aCalls).toHaveLength(3);
    // All 3 retries for "a" reused the same writeID.
    expect(aCalls[1][3]).toBe(aCalls[0][3]);
    expect(aCalls[2][3]).toBe(aCalls[0][3]);

    expect(failed).toHaveBeenCalledTimes(1);
    expect(failed).toHaveBeenCalledWith("a", "unsaved copy A", expect.any(Error));
    expect(q.status("b")).toBe("idle");
    expect(q.status("a")).toBe("failed");
    expect(q.unsavedText("a")).toBe("unsaved copy A");
    expect(q.pendingCount()).toBe(1);

    // Reopening "a" preserves the copyable unsaved local text.
    expect(q.open("a", "base-a", "")).toBe("unsaved copy A");
    expect(q.status("a")).toBe("failed");

    // Manual retry succeeds once storage recovers, reusing the same writeID.
    failA = false;
    expect(q.retry("a")).toBe(true);
    await flushMicrotasks();
    expect(q.status("a")).toBe("idle");
    expect(q.pendingCount()).toBe(0);
    expect(write.mock.calls[4][3]).toBe(aCalls[0][3]);

    // Also test explicit dismiss() on a failed session.
    failA = true;
    q.save("a", "another failed draft");
    await vi.runAllTimersAsync();
    expect(q.status("a")).toBe("failed");
    expect(q.unsavedText("a")).toBe("another failed draft");
    expect(q.dismiss("a")).toBe(true);
    expect(q.status("a")).toBe("idle");
    expect(q.pendingCount()).toBe(0);
  } finally {
    vi.useRealTimers();
  }
});
