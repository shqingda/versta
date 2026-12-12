// Motion helpers: what CSS cannot do alone. Leaving needs the element to
// stay until its exit transition ends; view transitions need the update
// wrapped. The motions themselves are all in styles/motion.css.
import { useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";

/** settled resolves when the element's transitions and animations end, or after 2 s. */
export async function settled(el: Element): Promise<void> {
  const running = el.getAnimations({ subtree: true }).filter(a => a.effect?.getTiming().iterations !== Infinity);
  if (running.length === 0) return;
  await Promise.race([
    Promise.allSettled(running.map((a) => a.finished)),
    new Promise((r) => setTimeout(r, 2000)),
  ]);
}

/**
 * usePresence keeps the last non-null value shown while it leaves: when
 * value turns null, the element is marked hidden (its CSS exit transition
 * runs) and dropped once the transition ends, at once when there is none.
 */
export function usePresence<T, E extends Element = HTMLDivElement>(value: T | null | undefined) {
  const [shown, setShown] = useState<T | null>(value ?? null);
  const [leaving, setLeaving] = useState(false);
  const ref = useRef<E>(null);
  const gen = useRef(0);

  useLayoutEffect(() => {
    ++gen.current;
    if (value != null) {
      setShown(value);
      setLeaving(false);
      return;
    }
    if (shown == null) return;
    setLeaving(true);
  }, [value]); // eslint-disable-line react-hooks/exhaustive-deps

  useLayoutEffect(() => {
    if (!leaving) return;
    const g = gen.current;
    const el = ref.current;
    if (!el) {
      setShown(null);
      setLeaving(false);
      return;
    }
    // The [hidden] style is applied now; its transitions start on this frame.
    void settled(el).then(() => {
      if (gen.current !== g) return; // shown again meanwhile
      setShown(null);
      setLeaving(false);
    });
  }, [leaving]);

  return { shown, hidden: leaving, ref };
}

/**
 * transition runs update inside a view transition, where the page supports
 * them and is visible; the DOM changes synchronously within it.
 */
export function transition(update: () => void) {
  const doc = document as Document & { startViewTransition?: (cb: () => void) => unknown };
  if (!doc.startViewTransition || document.visibilityState !== "visible") {
    update();
    return;
  }
  doc.startViewTransition(() => flushSync(update));
}

/** vtName is a view-transition-name for an ID that may not be a CSS identifier. */
export function vtName(prefix: string, id: string): string {
  return prefix + "-" + id.replace(/[^a-zA-Z0-9_-]/g, "_");
}
