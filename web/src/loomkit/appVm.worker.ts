import { evaluateApp } from "./appVmRuntime";
import type { AppRequest } from "./appVmLimits";

self.onmessage = async ({ data }: MessageEvent<AppRequest>) => {
  self.onmessage = null;
  self.postMessage(await evaluateApp(data));
};
