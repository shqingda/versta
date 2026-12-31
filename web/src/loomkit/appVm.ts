import AppWorker from "./appVm.worker?worker&inline";
import { appLimits, within, type AppInput, type AppRequest } from "./appVmLimits";

let running = 0;

/** Each render runs once. Neither leaving the viewport nor a superseding event can publish an old result. */
export function runApp(source: string, input: AppInput, finish: (result: string | null) => void): () => void {
  let worker: Worker | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;
  const cancel = () => {
    if (stopped) return;
    stopped = true;
    clearTimeout(timer);
    if (worker) {
      worker.terminate();
      running--;
    }
  };
  const receive = (result: unknown) => {
    if (stopped) return;
    cancel();
    finish(within(result, appLimits.output) ? result : null);
  };
  try {
    if (running < appLimits.workers && within(source, appLimits.source)) {
      const { state, event, inputs, project } = input;
      const data = JSON.stringify({ state, event, inputs, project });
      if (within(data, appLimits.input)) {
        worker = new AppWorker();
        running++;
        worker.onmessage = e => receive(e.data);
        worker.onmessageerror = () => receive(null);
        worker.onerror = e => { e.preventDefault(); receive(null); };
        timer = setTimeout(() => receive(null), appLimits.timeout);
        worker.postMessage({ source, input: data } satisfies AppRequest);
        return cancel;
      }
    }
  } catch {
    // Serialization, worker construction and posting can all fail before a response is possible.
  }
  cancel();
  finish(null);
  return cancel;
}
