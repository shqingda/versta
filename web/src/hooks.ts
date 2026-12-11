import { useSyncExternalStore } from "react";
import { getState, subscribe, type State } from "./store";

/** useView reads a part of the view; the component renders when it changes. */
export function useView<T>(select: (s: State) => T): T | undefined {
  return useSyncExternalStore(subscribe, () => {
    const s = getState();
    return s ? select(s) : undefined;
  });
}
