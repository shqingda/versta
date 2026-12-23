import { describe, expect, test } from "vitest";
import { failure, redact } from "./errors";

test("provider and bridge failures hide credentials and preserve uncertainty", () => {
  expect(failure('{"error":{"message":"403 token=abcdef"}}')).toEqual({ kind: "permission", message: "403 token=•••" });
  expect(failure(Error("bridge timeout Bearer abc.def"))).toEqual({ kind: "uncertain", message: "bridge timeout Bearer •••" });
  expect(failure("Authorization: Basic abc123").message).not.toContain("abc123");
  expect(failure("offline").kind).toBe("connection");
  expect(failure("bad model").kind).toBe("business");
});

describe("redact ANSI stripping and credential masking", () => {
  test("strips CSI, SGR, and 8-bit C1 CSI sequences cleanly", () => {
    expect(redact("\x1b[31mred\x1b[0m")).toBe("red");
    expect(redact("\x1b[?2004h\x1b[1 qready\x1b[?2004l")).toBe("ready");
    expect(redact("\u009b32mgreen\u009b0m")).toBe("green");
  });

  test("strips ESC intermediate charset sequences without leaking final byte", () => {
    expect(redact("\x1b(Bhello")).toBe("hello");
    expect(redact("foo\x1b(B\x1b[mbar")).toBe("foobar");
    expect(redact("\x1b)0\x1b#8ok")).toBe("ok");
  });

  test("strips terminated OSC, DCS, SOS, PM, and APC sequences", () => {
    expect(redact("a\x1b]0;title\x07b")).toBe("ab");
    expect(redact("a\x1b]8;;https://example.com\x1b\\link\x1b]8;;\x1b\\b")).toBe("alinkb");
    expect(redact("a\u009d0;title\u009cb")).toBe("ab");
    expect(redact("a\x1bP1+q544e\x1b\\b\x1bXsos\x1b\\c\x1b^pm\x1b\\d\x1b_apc\x1b\\e")).toBe("abcde");
  });

  test("unterminated OSC and DCS never swallow subsequent lines", () => {
    expect(redact("ok\x1b]0;title\nline2\nline3")).toBe("ok\nline2\nline3");
    expect(redact("ok\x1bP1+q544e\nline2")).toBe("ok\nline2");
    expect(redact("ok\x1b]0;broken\x1b[31mred\x1b[0m")).toBe("okred");
    const longLine = "pre\x1b]0;" + "a".repeat(5000) + "TAIL";
    const cleaned = redact(longLine);
    expect(cleaned.startsWith("pre")).toBe(true);
    expect(cleaned.endsWith("TAIL")).toBe(true);
    expect(cleaned).not.toContain("\x1b");
  });

  test("truncated CSI and bare ESC never eat following lines or non-ASCII", () => {
    expect(redact("abc\x1b[3\ndef")).toBe("abc\ndef");
    expect(redact("abc\x1b[3中def")).toBe("abc中def");
    expect(redact("abc\x1b[3")).toBe("abc");
    expect(redact("foo\x1b\nbar\x1b中")).toBe("foo\nbar中");
  });

  test("redacts secrets split across ANSI escapes", () => {
    expect(redact("token=\x1b[31msupersecret123\x1b[0m")).toBe("token=•••");
    expect(redact("Bearer \x1b(B\x1b[32mmy.jwt.token\x1b[0m")).toBe("Bearer •••");
    const auth = redact("Authorization:\x1b(B\x1b[32m Bearer my.jwt.token\x1b[0m");
    expect(auth).not.toContain("my.jwt.token");
    expect(auth).not.toContain("\x1b");
    expect(auth).not.toContain("B ");
    expect(auth).toContain("•••");
    expect(redact("api_key=\x1b[33msk-live123456\x1b[0m")).toBe("api_key=•••");
    expect(redact("https://user:pass@example.com/path")).toBe("https://•••@example.com/path");
  });

  test("preserves literal [0m, Chinese, emoji, and normal text", () => {
    const plain = "中文🎉 literal [0m and [31m stay\nsecond line";
    expect(redact(plain)).toBe(plain);
  });
});

describe("failure error classification", () => {
  test("classifies mid-flight receipt uncertainty as uncertain", () => {
    expect(failure('{"error":{"code":"uncertain","message":"connection lost while sending"}}')).toEqual({
      kind: "uncertain",
      message: "connection lost while sending",
    });
    expect(failure({ error: { code: "uncertain", message: "receipt unknown" } })).toEqual({
      kind: "uncertain",
      message: "receipt unknown",
    });
    expect(failure("Send unconfirmed after disconnect").kind).toBe("uncertain");
    expect(failure("操作结果未知").kind).toBe("uncertain");
    expect(failure("结果待核对").kind).toBe("uncertain");
    expect(failure("request timed out").kind).toBe("uncertain");
  });

  test("classifies Not connected and connection-loss errors as connection", () => {
    expect(failure("Not connected").kind).toBe("connection");
    expect(failure(Error("Not connected")).kind).toBe("connection");
    expect(failure("未连接").kind).toBe("connection");
    expect(failure("disconnected").kind).toBe("connection");
    expect(failure("connection closed").kind).toBe("connection");
    expect(failure("connection lost").kind).toBe("connection");
    expect(failure('{"error":{"code":"disconnected","message":"kernel gone"}}')).toEqual({
      kind: "connection",
      message: "kernel gone",
    });
  });

  test("keeps permission and business errors distinct", () => {
    expect(failure('{"error":{"code":"permission","message":"denied"}}')).toEqual({
      kind: "permission",
      message: "denied",
    });
    expect(failure("draft_conflict").kind).toBe("business");
    expect(failure("busy").kind).toBe("business");
    expect(failure("Invalid connection string").kind).toBe("business");
  });
});
