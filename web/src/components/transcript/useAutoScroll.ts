import { useEffect, useRef, useState } from "react";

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
    const ro = new ResizeObserver(() => {
      const el = scroller.current;
      if (el && stick.current) pin(el);
    });
    ro.observe(inner);
    return () => ro.disconnect();
  }, []);
  return { pin, pinnedTop, scroller, content, away, setAway, stick, viewport, setViewport };
}
