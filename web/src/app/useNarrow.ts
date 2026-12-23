import { useLayoutEffect, useState } from "react";

/** 主界面放不下对话和旁边的概览。 */
export function useNarrow() {
  const [el, stage] = useState<HTMLElement | null>(null);
  const [narrow, setNarrow] = useState(false);
  useLayoutEffect(() => {
    if (!el) return;
    const css = getComputedStyle(el);
    const size = (name: string) => parseFloat(css.getPropertyValue("--size-" + name));
    const least = size("sessionMin") + size("overview");
    const observer = new ResizeObserver(([entry]) => setNarrow(entry!.contentRect.width < least));
    observer.observe(el);
    return () => observer.disconnect();
  }, [el]);
  return [stage, narrow] as const;
}
