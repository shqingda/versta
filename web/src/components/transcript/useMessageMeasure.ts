import { useCallback, useMemo, useRef, useState } from "react";

export function useMessageMeasure() {
  const heights = useRef(new Map<string, number>());
  const [revision, remeasure] = useState(0);
  const observer = useMemo(() => new ResizeObserver(entries => {
    let changed = false;
    for (const { target } of entries) {
      const el = target as HTMLDivElement;
      const id = el.dataset.row!;
      const h = el.offsetHeight;
      if (h > 0 && heights.current.get(id) !== h) {
        heights.current.set(id, h);
        changed = true;
      }
    }
    if (changed) remeasure(n => n + 1);
  }), []);
  const measure = useCallback((el: HTMLDivElement | null) => {
    if (!el) return;
    observer.observe(el);
    return () => observer.unobserve(el);
  }, [observer]);
  return { heights, measure, revision };
}
