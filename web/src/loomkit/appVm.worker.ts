import { evaluateApp } from "./appVmRuntime";
import type { AppJob } from "./appVmLimits";

self.onmessage = async ({ data }: MessageEvent<AppJob>) => {
  self.postMessage({ id: data.id, result: await evaluateApp(data) });
};
