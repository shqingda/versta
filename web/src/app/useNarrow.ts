import { useLayoutEffect, useState } from "react";

/** 放不下完整宽度的输入框和旁边的概览，这时概览是浮着的卡片。 */
export function useNarrow() {
  const [el, stage] = useState<HTMLElement | null>(null);
  const [narrow, setNarrow] = useState(false);
  useLayoutEffect(() => {
    if (!el) return;
    const css = getComputedStyle(el);
    const size = (name: string) => parseFloat(css.getPropertyValue("--size-" + name));
    const least = size("transcript") + 80 + size("overview");
    const observer = new ResizeObserver(([entry]) => setNarrow(entry!.contentRect.width < least));
    observer.observe(el);
    return () => observer.disconnect();
  }, [el]);
  return [stage, narrow] as const;
}
