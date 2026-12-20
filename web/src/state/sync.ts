import { events, Versta, type Patch } from "../mygo";
import { reportFailure } from "../actions";
import { applyPatch } from "./patch";
import { fromView, type State } from "./snapshot";

export function synchronize(publish: (state: State) => void) {
  let current: State | undefined;
  let pending = false;
  let delay = 200;
  const queue = new Map<number, Patch>();

  function drain() {
    if (!current) return;
    let patch;
    while ((patch = queue.get(current.rev + 1))) {
      queue.delete(patch.rev);
      current = applyPatch(current, patch)!;
    }
    publish(current);
  }

  async function refresh() {
    if (pending) return;
    pending = true;
    try {
      const view = await Versta.snapshot();
      if (!current || view.rev > current.rev) {
        current = fromView(view);
        for (const rev of queue.keys()) if (rev <= view.rev) queue.delete(rev);
        drain();
      }
    } catch (error) {
      reportFailure(error);
    } finally {
      if (!current || queue.size) {
        setTimeout(() => {
          pending = false;
          if (!current || queue.size) void refresh();
        }, delay);
        delay = Math.min(delay * 2, 5000);
      } else {
        delay = 200;
        pending = false;
      }
    }
  }

  events.view.on(patch => {
    if (current && patch.rev <= current.rev) return;
    queue.set(patch.rev, patch);
    drain();
    if (queue.size) void refresh();
  });
  return refresh();
}
