import { expect, test } from "vitest";
import { failure } from "./errors";

test("provider and bridge failures hide credentials and preserve uncertainty", () => {
  expect(failure('{"error":{"message":"403 token=abcdef"}}')).toEqual({ kind: "permission", message: "403 token=•••" });
  expect(failure(Error("bridge timeout Bearer abc.def"))).toEqual({ kind: "uncertain", message: "bridge timeout Bearer •••" });
  expect(failure("Authorization: Basic abc123").message).not.toContain("abc123");
  expect(failure("offline").kind).toBe("connection");
  expect(failure("bad model").kind).toBe("business");
});
