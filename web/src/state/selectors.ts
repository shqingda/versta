import { useSyncExternalStore } from "react";
import { subscribe, getState } from "./store";
import type { State } from "./snapshot";

/** useView reads a part of the view; the component renders when it changes. */
export function useView<T>(select: (s: State) => T): T | undefined {
  return useSyncExternalStore(subscribe, () => {
    const s = getState();
    return s ? select(s) : undefined;
  });
}
