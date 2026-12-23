import { expect, test, vi } from "vitest";
import { useAttachments } from "./components/dock/useAttachments";
const mocks = vi.hoisted(() => ({ attachImages: vi.fn(), reportFailure: vi.fn() }));
vi.mock("react", () => ({useRef: (current: unknown) => ({current}), useLayoutEffect: (f: () => void) => f(), useState: () => [false, vi.fn()]}));
vi.mock("./store", () => ({getState: () => ({current: {id: "s"}})}));
vi.mock("./locales", () => ({messages: {}}));
vi.mock("./actions", () => mocks);
vi.mock("./mygo", () => ({Versta: mocks}));
test("block send until ordered batch commits; failed reads never attach a subset", async () => {
  const readers: FileReader[] = [];
  vi.stubGlobal("FileReader", class { readAsDataURL() { readers.push(this as unknown as FileReader); } });
  try {
    const hook = useAttachments("s", () => {});
    const files = ["a", "b"].map(name => ({name, size: 1} as File));
    const done = hook.attachImages(files);
    expect(hook.blocked()).toBe(true);
    for (const i of [1,0]) Object.assign(readers[i], {result:`data:,${i}`}).onload?.({} as ProgressEvent<FileReader>);
    await done;
    expect(mocks.attachImages).toHaveBeenCalledWith("s", ["a","b"], ["0","1"]);
    expect(hook.blocked()).toBe(false);
    const failed = hook.attachImages(files);
    readers[2].onerror?.({} as ProgressEvent<FileReader>);
    await failed;
    expect(mocks.reportFailure).toHaveBeenCalled();
    expect(mocks.attachImages).toHaveBeenCalledTimes(1);
  } finally { vi.unstubAllGlobals(); }
});
