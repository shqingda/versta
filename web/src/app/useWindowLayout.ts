import { useEffect, useState } from "react";

export function useWindowLayout() {
  const [narrow, setNarrow] = useState(false);
  useEffect(() => {
    const el = document.querySelector<HTMLElement>(".win")!;
    const css = getComputedStyle(el);
    const min = (name: string) => parseFloat(css.getPropertyValue("--size-" + name));
    const threshold = min("sidebarMin") + min("sessionMin") + min("inspectorMin") + 2 * min("inset");
    const observer = new ResizeObserver(([entry]) => {
      setNarrow(entry!.contentRect.width < threshold);
    });
    observer.observe(el);
    let timer: number | undefined;
    const onResize = () => {
      document.documentElement.dataset.resizing = "true";
      window.clearTimeout(timer);
      timer = window.setTimeout(() => { delete document.documentElement.dataset.resizing; }, 180);
    };
    window.addEventListener("resize", onResize, { passive: true });
    return () => {
      observer.disconnect();
      delete document.documentElement.dataset.resizing;
      window.removeEventListener("resize", onResize);
      window.clearTimeout(timer);
    };
  }, []);
  return narrow;
}
