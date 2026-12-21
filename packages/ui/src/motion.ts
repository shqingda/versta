// CSS 决定动画曲线和时长。这里负责退出时保留节点、结束后卸载，以及同步提交视图切换。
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

export function reducedMotion() {
  const mode = document.documentElement.dataset.motion;
  return mode === "reduce" || (mode !== "full" && matchMedia("(prefers-reduced-motion: reduce)").matches);
}

// Exact solution of the critically damped spring. Response is in seconds.
// A new target changes displacement but keeps the current velocity.
export function springStep(position: number, velocity: number, seconds: number, response = .32) {
  const omega = 2 * Math.PI / response;
  const b = velocity + omega * position;
  const decay = Math.exp(-omega * seconds);
  return {
    position: (position + b * seconds) * decay,
    velocity: (velocity - omega * b * seconds) * decay,
  };
}

/** Animate a layout change without moving focus or delaying the next input. */
export function useVerticalSpring(enabled: boolean, identity?: string) {
  const ref = useRef<HTMLDivElement>(null);
  const motion = useRef({ top: 0, position: 0, velocity: 0, frame: 0, time: 0, identity, enabled });
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const m = motion.current;
    const top = el.offsetTop;
    const animate = m.enabled !== enabled && m.identity === identity && !!identity && !reducedMotion();
    m.enabled = enabled;
    m.identity = identity;
    cancelAnimationFrame(m.frame);
    if (!animate) {
      m.velocity = m.position = 0;
      el.style.removeProperty("translate");
    } else {
      m.position += m.top - top;
      m.time = performance.now();
      const tick = (now: number) => {
        const dt = Math.max(0, now - m.time) / 1000;
        m.time = now;
        Object.assign(m, springStep(m.position, m.velocity, dt));
        if (reducedMotion() || (Math.abs(m.position) < .25 && Math.abs(m.velocity) < 5)) {
          m.position = m.velocity = 0;
          el.style.removeProperty("translate");
          return;
        }
        el.style.translate = "0 " + m.position + "px";
        m.frame = requestAnimationFrame(tick);
      };
      tick(m.time);
    }
    m.top = top;
    const observer = new ResizeObserver(() => { m.top = el.offsetTop; });
    observer.observe(el);
    if (el.parentElement) observer.observe(el.parentElement);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(m.frame);
    };
  }, [enabled, identity]);
  return ref;
}
