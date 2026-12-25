import { beforeEach, expect, test } from "vitest";
import { answered, showRequest, typed, typing } from "./answering";

let now = 0;
beforeEach(() => {
  now += 1e6;
  showRequest("", now);
});

test("a request coming up while the user types does not take the words", () => {
  typed(now);
  showRequest("a", now + 100);
  expect(typing(now + 200)).toBe(true);
  expect(answered(now + 200)).toBe("");
  typed(now + 300);
  expect(answered(now + 400)).toBe("");
});

test("after a pause, words are for the request", () => {
  typed(now);
  showRequest("a", now + 100);
  typed(now + 2000);
  typed(now + 2100);
  expect(answered(now + 2150)).toBe("a");
  expect(typing(now + 2150)).toBe(true);
});

test("words finished long ago and sent now answer it", () => {
  typed(now);
  showRequest("a", now + 100);
  expect(answered(now + 1600)).toBe("a");
});

test("words begun as it comes up are not for it", () => {
  showRequest("a", now);
  typed(now + 100);
  expect(answered(now + 200)).toBe("");
});

test("the next request does not inherit the words", () => {
  showRequest("a", now);
  typed(now + 2000);
  expect(answered(now + 2100)).toBe("a");
  showRequest("b", now + 2200);
  expect(answered(now + 2300)).toBe("");
});
