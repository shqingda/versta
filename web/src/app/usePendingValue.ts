import { useLayoutEffect, useRef, useState } from "react";
import { act } from "../actions";

// A patch and its RPC completion can arrive in either order, and what comes
// back need not be what was asked for: Go may refuse, adjust or supersede it.
// The local choice therefore only bridges the gap. It never outlives an
// answer that differs from it.
export type Pending<T> = {
  value: T;
  confirmed: boolean;
  /** Saved values that were on their way before this choice. They are not its answer. */
  stale: readonly T[];
};

/** How long a confirmed choice waits for its patch before the saved value shows again. */
const PATCH_WAIT = 3000;

export function choose<T>(current: Pending<T> | undefined, saved: T, value: T): Pending<T> {
  return { value, confirmed: false, stale: current ? [...current.stale, current.value, saved] : [saved] };
}

/** Whether the choice is over, and the saved value is to be shown. */
export function settled<T>(pending: Pending<T>, saved: T): boolean {
  return pending.confirmed && (pending.value === saved || !pending.stale.includes(saved));
}

/** Shows a choice at once, until the saved value catches up with it. */
export function usePendingValue<T>(saved: T) {
  const latest = useRef<object | undefined>(undefined);
  const [pending, set] = useState<Pending<T>>();
  useLayoutEffect(() => {
    if (!pending?.confirmed) return;
    const clear = () => set(current => current === pending ? undefined : current);
    if (settled(pending, saved)) return clear();
    const timer = setTimeout(clear, PATCH_WAIT);
    return () => clearTimeout(timer);
  }, [pending, saved]);

  function commit(value: T, write: () => Promise<unknown> | void) {
    const token = latest.current = {};
    const request = choose(pending, saved, value);
    set(request);
    const result = write();
    if (!result) {
      set(undefined);
      return;
    }
    act(result.then(() => {
      set(current => current === request ? { ...request, confirmed: true } : current);
    }, error => {
      // An older rejection cannot roll back the choice that replaced it.
      if (latest.current !== token) return;
      set(current => current === request ? undefined : current);
      throw error;
    }));
  }
  function reset() {
    latest.current = undefined;
    set(undefined);
  }
  return [pending ? pending.value : saved, commit, reset] as const;
}
