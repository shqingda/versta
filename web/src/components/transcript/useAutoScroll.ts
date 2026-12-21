import { useEffect, useRef, useState } from "react";

/** .win 上的事件：输入区换了高度，--dock-h 已经更新。 */
export const DOCK_RESIZE = "dock-resize";

export function useAutoScroll() {
  const scroller = useRef<HTMLDivElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const [away, setAway] = useState(false);
  const stick = useRef(true);
  const pinnedTop = useRef(0);
  function pin(el: HTMLElement) {
    el.scrollTop = el.scrollHeight;
    pinnedTop.current = el.scrollTop;
  }
  const [viewport, setViewport] = useState({ top: 0, height: 800 });
  // 流式增量不重建整个列表时，由内容高度变化维持贴底。
  useEffect(() => {
    const inner = content.current;
    if (!inner || typeof ResizeObserver === "undefined") return;
    const follow = () => {
      const el = scroller.current;
      if (el && stick.current) pin(el);
    };
    const ro = new ResizeObserver(follow);
    ro.observe(inner);
    // The padding that clears the dock changes the scrollport content box,
    // even when every message keeps exactly the same height.
    if (scroller.current) ro.observe(scroller.current);
    // That padding is written while the dock's own size is being observed.
    // Elements as deep as the dock are then only observed on the next frame,
    // which showed the last message under a growing card for one frame.
    const win = inner.closest(".win");
    win?.addEventListener(DOCK_RESIZE, follow);
    return () => {
      ro.disconnect();
      win?.removeEventListener(DOCK_RESIZE, follow);
    };
  }, []);
  return { pin, pinnedTop, scroller, content, away, setAway, stick, viewport, setViewport };
}
