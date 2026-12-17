import { composing } from "./keys";
import { Versta } from "./mygo";
import { act } from "./actions";
import { createContext, useRef, useEffect, useSyncExternalStore } from "react";
import { getState, subscribe, type State } from "./store";
import type { Capability } from "./mygo";

// A departing panel keeps its last rendered contents until it slides out.
export const PanelContent = createContext<Pick<State, "inspector" | "changes"> | null>(null);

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

// 现在打开着的浮层怎样关闭。
let closeOpen: (() => void) | undefined;

/**
 * useDismiss closes a popover on outside pointerdown or Escape, or when
 * another one opens: 打开按钮会拦下 pointerdown，好让自己再点一次能关，
 * 别的浮层因此收不到这次点击，要在这里关掉。
 */
export function useDismiss(open: boolean, close: () => void) {
  useEffect(() => {
    if (!open) return;
    closeOpen?.();
    closeOpen = close;
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !composing(e) && !e.defaultPrevented) {
        if (e.target instanceof HTMLInputElement && e.target.hasAttribute("data-handles-escape")) return;
        e.stopPropagation();
        close();
      }
    };
    window.addEventListener("pointerdown", close);
    window.addEventListener("keydown", key, true);
    return () => {
      if (closeOpen === close) closeOpen = undefined;
      window.removeEventListener("pointerdown", close);
      window.removeEventListener("keydown", key, true);
    };
  }, [open]); // eslint-disable-line react-hooks/exhaustive-deps
}

// Consume once, including when a lazy pane mounts after the action arrives.
export function useControl(name: string, show: () => void) {
  const rev = useView((s) => s.app.control === name ? s.app.controlRev : undefined);
  const seen = useRef(0);
  useEffect(() => {
    if (!rev || seen.current === rev) return;
    seen.current = rev;
    show();
    act(Versta.controlShown(rev));
  }, [rev]);
}
