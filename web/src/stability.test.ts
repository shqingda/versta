import { expect, test, vi } from "vitest";
import { draftWrites } from "./components/dock/draftWrites";
import { redact } from "./errors";

function hashHex(text: string): string {
  let h = 0x811c9dc5;
  for (let i = 0; i < text.length; i++) {
    h ^= text.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h.toString(16).padStart(8, "0");
}

function draftBase(text: string, writeID: string): string {
  const rev = hashHex(text);
  return writeID ? `${rev}:${writeID}` : rev;
}

// Mirrors host/store WriteDraft + DraftSnapshot: tracks both draft text and
// revision:<id> ownership token so same content with a different writeID conflicts
// while an exact writeID replay succeeds idempotently.
function createDraftServer() {
  const texts = new Map<string, string>();
  const tokens = new Map<string, string>();

  function snapshot(id: string) {
    const text = texts.get(id) ?? "";
    const token = tokens.get(id) ?? "";
    return { text, base: draftBase(text, token) };
  }

  function write(id: string, text: string, expected: string, writeID: string): string {
    const { base: current } = snapshot(id);
    if (expected !== "" && current !== expected && (!writeID || current !== draftBase(text, writeID))) {
      throw new Error("draft_conflict");
    }
    if (writeID !== "") {
      if (expected === "") throw new Error("bad_request: invalid draft identity");
      tokens.set(id, writeID);
    } else {
      tokens.delete(id);
    }
    if (text === "") texts.delete(id);
    else texts.set(id, text);
    return draftBase(text, writeID);
  }

  return { snapshot, write };
}

test("lost ack on persisted text then send", async () => {
  const server = createDraftServer();
  let first = true;
  let rejectFirst!: (err: Error) => void;
  const fail = vi.fn();

  const q = draftWrites(async (id, text, base, writeID) => {
    const next = server.write(id, text, base, writeID);
    if (!first) return next;
    first = false;
    return new Promise<string>((_, reject) => {
      rejectFirst = reject;
    });
  }, fail);

  const init = server.snapshot("a");
  q.open("a", init.base, init.text);
  q.save("a", "sent");
  q.save("a", "");
  q.ready(false);
  rejectFirst(new Error("disconnect"));
  await new Promise((r) => setTimeout(r, 0));

  q.ready(true);
  await new Promise((r) => setTimeout(r, 0));

  expect(fail).not.toHaveBeenCalled();
  const after = server.snapshot("a");
  expect(after.text).toBe("");
  expect(q.open("a", after.base, after.text)).toBe("");
});

test("same content with different writeID conflicts while exact writeID replay succeeds", async () => {
  const server = createDraftServer();
  const init = server.snapshot("a");

  // Window 1 persists "sent" with w1.
  const baseW1 = server.write("a", "sent", init.base, "w1");
  // Replay with the exact same writeID succeeds idempotently.
  expect(server.write("a", "sent", init.base, "w1")).toBe(baseW1);
  // Same content from Window 2 (different writeID) MUST conflict.
  expect(() => server.write("a", "sent", init.base, "w2")).toThrow("draft_conflict");
  // Same content with empty writeID MUST also conflict.
  expect(() => server.write("a", "sent", init.base, "")).toThrow("draft_conflict");

  // Client with unconfirmed writeID "w-local" must conflict against "w1" and never blind-clear.
  let rejectLocal!: (err: Error) => void;
  const fail = vi.fn();
  const q = draftWrites(
    async () =>
      new Promise<string>((_, reject) => {
        rejectLocal = reject;
      }),
    fail,
    { makeWriteID: () => "w-local" },
  );
  q.open("a", init.base, init.text);
  q.save("a", "sent");
  q.save("a", "");
  rejectLocal(new Error("Not connected"));
  q.ready(false);
  await Promise.resolve();

  const snap = server.snapshot("a");
  q.reconcile("a", snap.base, snap.text);
  expect(q.status("a")).toBe("conflict");
  expect(q.conflict("a")).toEqual({ localText: "", serverText: "sent", serverBase: baseW1 });
  expect(server.snapshot("a").text).toBe("sent");
});

test("retries stop at three, separate sessions", async () => {
  vi.useFakeTimers();
  try {
    const f = vi.fn();
    const w = vi.fn(async (id: string, text: string, _base: string, writeID: string) => {
      if (id === "a") throw new Error("storage unavailable");
      return draftBase(text, writeID);
    });
    const q = draftWrites(w, f);
    q.save("a", "text");
    q.save("b", "other");
    await vi.runAllTimersAsync();
    expect(w).toHaveBeenCalledTimes(4);
    expect(f).toHaveBeenCalledExactlyOnceWith("a", "text", expect.any(Error));
    expect(q.status("a")).toBe("failed");
    expect(q.unsavedText("a")).toBe("text");
    expect(q.status("b")).toBe("idle");
  } finally {
    vi.useRealTimers();
  }
});

test("render sanitization", () => {
  expect(redact("\x1b[0m测试")).toBe("测试");
  expect(redact("\x1b[32mok\x1b[0m")).toBe("ok");
  expect(redact("\x1b]0;window title\x07正文")).toBe("正文");
  expect(redact("token=\x1b[31msecret123\x1b[0m")).toBe("token=•••");
});
