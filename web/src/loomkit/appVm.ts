import AppWorker from "./appVm.worker?worker&inline";
import { appLimits, within, type AppInput, type AppJob } from "./appVmLimits";

let running = 0;
let serial = 0;
let idle: { worker: Worker; timer: ReturnType<typeof setTimeout> } | undefined;

function takeWorker() {
  if (!idle) return new AppWorker();
  const { worker, timer } = idle;
  idle = undefined;
  clearTimeout(timer);
  return worker;
}

// Keep one worker between adjacent successful events. Never hold a reference
// to a reply, component state or its callbacks while the worker is idle.
function park(worker: Worker) {
  worker.onmessage = worker.onmessageerror = worker.onerror = null;
  if (idle) return worker.terminate();
  const timer = setTimeout(() => {
    if (idle?.worker !== worker) return;
    idle = undefined;
    worker.terminate();
  }, appLimits.idle);
  idle = { worker, timer };
}

/** Each render runs once. Neither leaving the viewport nor a superseding event can publish an old result. */
export function runApp(source: string, input: AppInput, finish: (result: string | null) => void): () => void {
  let worker: Worker | undefined;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let stopped = false;
  const stop = (reuse: boolean) => {
    if (stopped) return;
    stopped = true;
    clearTimeout(timer);
    if (worker) {
      if (reuse) park(worker);
      else worker.terminate();
      running--;
      worker = undefined;
    }
  };
  const receive = (result: unknown) => {
    if (stopped) return;
    const reply = within(result, appLimits.output) ? result : null;
    stop(reply !== null);
    finish(reply);
  };
  const cancel = () => stop(false);
  try {
    if (running < appLimits.workers && within(source, appLimits.source)) {
      const { state, event, inputs, project } = input;
      const data = JSON.stringify({ state, event, inputs, project });
      if (within(data, appLimits.input)) {
        const id = ++serial;
        worker = takeWorker();
        running++;
        worker.onmessage = e => { if (e.data?.id === id) receive(e.data.result); };
        worker.onmessageerror = () => receive(null);
        worker.onerror = e => { e.preventDefault(); receive(null); };
        timer = setTimeout(() => receive(null), appLimits.timeout);
        worker.postMessage({ id, source, input: data } satisfies AppJob);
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
