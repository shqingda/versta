import { useLayoutEffect, useState } from "react";

/** 工作栏旁边至少给对话留这么宽。 */
const BESIDE_RAIL = 540;

/**
 * narrow：放不下完整宽度的输入框和旁边的概览，这时概览是浮着的卡片。
 * roomy：对话旁边放得下工作栏，放不下时计划留在输入框上方。
 */
export function useNarrow() {
  const [el, stage] = useState<HTMLElement | null>(null);
  const [{ narrow, roomy }, setRoom] = useState({ narrow: false, roomy: false });
  useLayoutEffect(() => {
    if (!el) return;
    const css = getComputedStyle(el);
    const size = (name: string) => parseFloat(css.getPropertyValue("--size-" + name));
    const least = size("transcript") + 80 + size("overview");
    const beside = BESIDE_RAIL + size("rail");
    const fit = (width: number) => setRoom((was) => {
      const now = { narrow: width < least, roomy: width >= beside };
      return was.narrow === now.narrow && was.roomy === now.roomy ? was : now;
    });
    fit(el.clientWidth); // 第一帧就放对地方
    const observer = new ResizeObserver(([entry]) => fit(entry!.contentRect.width));
    observer.observe(el);
    return () => observer.disconnect();
  }, [el]);
  return [stage, narrow, roomy] as const;
}
