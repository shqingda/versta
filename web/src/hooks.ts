import { useEffect, useSyncExternalStore } from "react";
import { getState, subscribe, type State } from "./store";
import type { Capability } from "./mygo";

/** useView reads a part of the view; the component renders when it changes. */
export function useView<T>(select: (s: State) => T): T | undefined {
  return useSyncExternalStore(subscribe, () => {
    const s = getState();
    return s ? select(s) : undefined;
  });
}

/** useCan tells what the kernel can do, by the names in app.missing. */
export function useCan(): (capability: Capability) => boolean {
  const missing = useView((s) => s.app.missing);
  return (capability) => !missing?.includes(capability);
}

/** useDismiss closes a popover on outside pointerdown or Escape. */
export function useDismiss(open: boolean, close: () => void) {
  useEffect(() => {
    if (!open) return;
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        close();
      }
    };
    window.addEventListener("pointerdown", close);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("pointerdown", close);
      window.removeEventListener("keydown", key, true);
    };
  }, [open]); // eslint-disable-line react-hooks/exhaustive-deps
}
