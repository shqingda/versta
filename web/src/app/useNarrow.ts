import { useLayoutEffect, useState } from "react";

/** 概览会盖住对话的一角：居中的正文右边放不下它。 */
export function useNarrow() {
  const [el, stage] = useState<HTMLElement | null>(null);
  const [narrow, setNarrow] = useState(false);
  useLayoutEffect(() => {
    if (!el) return;
    const css = getComputedStyle(el);
    const size = (name: string) => parseFloat(css.getPropertyValue("--size-" + name));
    const least = size("transcript") + 2 * size("overview");
    const observer = new ResizeObserver(([entry]) => setNarrow(entry!.contentRect.width < least));
    observer.observe(el);
    return () => observer.disconnect();
  }, [el]);
  return [stage, narrow] as const;
}
