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
    // 输入法还没提交时不搬动队列编辑框，旧版 WebKit 重新挂载会中断组词。
    let composing = false;
    const fit = (width: number) => setRoom((was) => {
      const now = { narrow: width < least, roomy: composing ? was.roomy : width >= beside };
      return was.narrow === now.narrow && was.roomy === now.roomy ? was : now;
    });
    const start = (event: CompositionEvent) => {
      composing = event.target instanceof HTMLTextAreaElement && !!event.target.closest(".queue-edit");
    };
    const end = () => {
      if (!composing) return;
      composing = false;
      fit(el.clientWidth);
    };
    el.addEventListener("compositionstart", start, true);
    el.addEventListener("compositionend", end, true);
    el.addEventListener("focusout", end, true);
    fit(el.clientWidth); // 第一帧就放对地方
    const observer = new ResizeObserver(([entry]) => fit(entry!.contentRect.width));
    observer.observe(el);
    return () => {
      observer.disconnect();
      el.removeEventListener("compositionstart", start, true);
      el.removeEventListener("compositionend", end, true);
      el.removeEventListener("focusout", end, true);
    };
  }, [el]);
  return [stage, narrow, roomy] as const;
}
