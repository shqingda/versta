import { useEffect, useRef, useState, type ReactNode } from "react";
import ToolWorker from "./tool.worker?worker&inline";
import { displayBlocks, type Block, type Vars } from "./core";
import { fits, limits, requestFor, type Tool } from "./tool";
import type { PanelOptions } from "./PanelView";

let running = 0;

// A worker runs exactly one request. Stop it on success, invalid responses,
// timeout, changed input, or when the owning reply leaves the visible window.
export function launch(request: string, finish: (result: Block[] | null) => void) {
  if (running >= 4 || !fits(request, limits.input)) {
    finish(null);
    return;
  }
  let worker: Worker | undefined, timer: ReturnType<typeof setTimeout>;
  const stop = () => {
    if (!worker) return;
    clearTimeout(timer);
    worker.terminate();
    worker = undefined;
    running--;
  };
  const receive = (data: unknown) => {
    if (!worker) return;
    stop();
    finish(displayBlocks(data));
  };
  try {
    worker = new ToolWorker();
    running++;
    worker.onmessage = e => receive(e.data);
    worker.onmessageerror = () => receive(null);
    worker.onerror = e => { e.preventDefault(); receive(null); };
    timer = setTimeout(() => receive(null), limits.ms);
    worker.postMessage(request);
  } catch {
    stop();
    finish(null);
  }
  return stop;
}

const defaults = {
  run: "Run estimate", retry: "Retry", busy: "Calculating…",
  failed: "Could not calculate within the limits. Check the inputs or simplify the estimate.",
};

export function ToolView({ tool, vars, draw, Button = "button", toolLabels = defaults }:
  Pick<PanelOptions, "Button" | "toolLabels"> & { tool: Tool; vars: Vars; draw: (blocks: Block[]) => ReactNode }) {
  // Activation is local to this mounted program. Restoring old choices or
  // scrolling a reply back into view must never execute model instructions.
  const [attempt, setAttempt] = useState(0);
  const started = useRef(0);
  const [result, setResult] = useState<{ request: string; blocks: Block[] | null }>();
  const request = attempt > 0 && requestFor(tool, vars);
  useEffect(() => {
    if (!request) return;
    // Run an explicit click immediately. Only drags need to settle.
    const run = () => launch(request, blocks => setResult({ request, blocks }));
    if (started.current !== attempt) {
      started.current = attempt;
      return run();
    }
    let cancel: (() => void) | undefined;
    const timer = setTimeout(() => { cancel = run(); }, 60);
    return () => { clearTimeout(timer); cancel?.(); };
  }, [request, attempt]);
  if (!attempt) return <Button type="button" onClick={() => setAttempt(1)}>{toolLabels.run}</Button>;
  if (request && result?.request !== request) return <span role="status">{toolLabels.busy}</span>;
  if (request && result?.blocks) return <>{draw(result.blocks)}</>;
  return <>
    <span role="alert">{toolLabels.failed}</span>
    <Button type="button" onClick={() => { setResult(undefined); setAttempt(n => n + 1); }}>{toolLabels.retry}</Button>
  </>;
}
