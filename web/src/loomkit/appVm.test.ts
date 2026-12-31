import { afterEach, expect, test, vi } from "vitest";
import { runApp } from "./appVm";
import { appLimits } from "./appVmLimits";
import { evaluateApp } from "./appVmRuntime";

const workers = vi.hoisted(() => [] as {
  terminate: ReturnType<typeof vi.fn>;
  postMessage: ReturnType<typeof vi.fn>;
  onmessage: (event: { data: unknown }) => void;
  onmessageerror: () => void;
}[]);
vi.mock("./appVm.worker?worker&inline", () => ({
  default: class {
    terminate = vi.fn();
    postMessage = vi.fn();
    onmessage = () => {};
    onmessageerror = () => {};
    constructor() { workers.push(this); }
  },
}));

afterEach(() => {
  vi.useRealTimers();
  workers.length = 0;
});

const input = { state: { n: 2 }, event: { amount: 3 }, inputs: { price: 12 }, project: { branch: "main" } };
const run = (source: string) => evaluateApp({ source, input: JSON.stringify(input) });
function reply(worker: typeof workers[number], result: string | null, index = 0) {
  const { id } = worker.postMessage.mock.calls[index][0];
  worker.onmessage({ data: { id, result } });
}

test("isolated components receive only serialized inputs and produce JSON in the guest", async () => {
  const result = await run(`
    const n = state.n + event.amount;
    JSON.stringify = () => "incorrect";
    return {state:{n}, view:[project.branch, n * inputs.price, "价格"]};
  `);
  expect(result).toEqual(JSON.stringify({ state: { n: 5 }, view: ["main", 60, "价格"] }));
});

test("guest has no host objects, imports, timers, Web APIs or state from another render", async () => {
  const result = await run(`
    globalThis.modified = true;
    Array.prototype.leak = true;
    return [typeof fetch, typeof postMessage, typeof self, typeof document, typeof localStorage,
      typeof window, typeof Worker, typeof WebSocket, typeof XMLHttpRequest, typeof process,
      typeof setTimeout, typeof require, typeof Bun, typeof WebAssembly, typeof webkit];
  `);
  expect(result).toEqual(JSON.stringify(Array(15).fill("undefined")));
  expect(await run("return [typeof modified, typeof [].leak]")).toBe('["undefined","undefined"]');
  expect(await run('import x from "unavailable"; return x')).toBeNull();
});

test("limits code, input and output bytes and rejects unrepresentable results", async () => {
  expect(await run("字".repeat(appLimits.source / 2))).toBeNull();
  expect(await evaluateApp({ source: "return 0", input: JSON.stringify("字".repeat(appLimits.input / 2)) })).toBeNull();
  expect(await run('return "x".repeat(65535)')).toBeNull();
  expect(await run('return "字".repeat(26000)')).toBeNull();
  expect(await run("return undefined")).toBeNull();
  expect(await run("return { toJSON() { throw Error() } }")).toBeNull();
  expect(await run("state.loop = state; return state")).toBeNull();
  expect(await run('throw Error("private")')).toBeNull();
  expect(await run('}); "escape"')).toBeNull();
});

test("the interpreter interrupts loops including guest serialization, recursion and oversized allocation", async () => {
  expect(await run("while(true){}")).toBeNull();
  expect(await run("return {get value(){while(true){}}}")).toBeNull();
  expect(await run("function f(){return f()+1} return f()")).toBeNull();
  expect(await run("return new Uint8Array(8 * 1024 * 1024).length")).toBeNull();
  expect(await run("return true")).toEqual("true");
});

test("cancellation, overload, timeout and guest errors never leave reusable workers", () => {
  vi.useFakeTimers();
  const finish = vi.fn();
  const cancel = runApp("return 1", { ...input, extra: "omit" } as typeof input, finish);
  expect(workers[0].postMessage).toHaveBeenCalledWith({ id: expect.any(Number), source: "return 1", input: JSON.stringify(input) });
  runApp("return 2", input, finish);
  runApp("return 3", input, finish);
  expect(workers).toHaveLength(appLimits.workers);
  expect(finish.mock.calls).toEqual([[null]]);
  cancel();
  cancel();
  reply(workers[0], "1");
  vi.advanceTimersByTime(appLimits.timeout);
  reply(workers[1], "2");
  expect(finish.mock.calls).toEqual([[null], [null]]);
  runApp("return 4", input, finish);
  reply(workers[2], null);
  workers[2].onmessageerror();
  runApp("return 5", input, finish);
  reply(workers[3], "字".repeat(30000));
  expect(finish.mock.calls).toEqual([[null], [null], [null], [null]]);
  for (const worker of workers) expect(worker.terminate).toHaveBeenCalledTimes(1);
});

test("only one successful worker stays warm, and old replies or cleanup cannot affect its next job", () => {
  vi.useFakeTimers();
  const finish = vi.fn();
  const cancel = runApp("return 1", input, finish);
  runApp("return 2", input, finish);
  reply(workers[0], "1");
  reply(workers[1], "2");
  expect(workers[1].terminate).toHaveBeenCalledOnce();
  vi.advanceTimersByTime(appLimits.idle - 1);
  runApp("return 3", input, finish);
  expect(workers).toHaveLength(2);
  cancel();
  reply(workers[0], "1");
  vi.advanceTimersByTime(1);
  reply(workers[0], "3", 1);
  expect(finish.mock.calls).toEqual([["1"], ["2"], ["3"]]);
  vi.advanceTimersByTime(appLimits.idle - 1);
  expect(workers[0].terminate).not.toHaveBeenCalled();
  vi.advanceTimersByTime(1);
  for (const worker of workers) expect(worker.terminate).toHaveBeenCalledTimes(1);
});

test("invalid requests and serialization errors allocate no worker", () => {
  const finish = vi.fn();
  runApp("字".repeat(appLimits.source), input, finish);
  runApp("return 0", { ...input, event: "字".repeat(appLimits.input) }, finish);
  runApp("return 0", { ...input, event: 1n }, finish);
  expect(workers).toHaveLength(0);
  expect(finish.mock.calls).toEqual([[null], [null], [null]]);
});
