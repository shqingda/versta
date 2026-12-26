import { flushSync } from "react-dom";
import { useEffect, useRef } from "react";

/** 过了边界越拖越沉，不是一下子卡住。 */
export function soften(raw: number, min: number, max: number) {
  const at = Math.min(max, Math.max(min, raw)), over = raw - at;
  return at + (over * .55 * 200) / (200 + .55 * Math.abs(over));
}

/** PanelDivider is the edge a panel is dragged by. Pulled in past half its least width and let go, the panel shuts. */
export function PanelDivider({ side, save, shut }: { side: "left" | "right"; save: (width: number) => void; shut?: () => void }) {
  const cleanup = useRef<(() => void) | null>(null);
  useEffect(() => () => cleanup.current?.(), []);
  const left = side === "left";
  const prop = left ? "--left-preview" : "--right-preview";
  return <div className={`divider ${side}`} onDoubleClick={() => save(0)} onPointerDown={e => {
    if (e.button !== 0 || !e.isPrimary) return;
    e.preventDefault();
    const handle = e.currentTarget;
    const win = handle.parentElement!;
    const root = document.documentElement;
    const panel = win.querySelector<HTMLElement>(left ? ".sb" : ".insp");
    if (!panel || root.dataset.dragging) return;
    const css = getComputedStyle(win);
    const px = (name: string) => parseFloat(css.getPropertyValue(name)) || 0;
    const winW = win.offsetWidth;
    const sbGap = px("--sb-gap");
    const minW = left ? px("--size-sidebarMin") : px("--size-inspectorMin");
    const sessionMin = px("--size-sessionMin");
    const sbCur = win.classList.contains("nosb") ? 0 : (win.querySelector<HTMLElement>(".sb")?.offsetWidth ?? 0) + 2 * sbGap;
    const inspOpen = !!win.querySelector(".main.with-insp");
    const maxW = left
      ? Math.min(px("--size-sidebarMax"), inspOpen ? winW - sessionMin - px("--size-inspectorMin") - 2 * sbGap : winW - sessionMin - 2 * sbGap)
      : Math.min(2000, winW - sbCur - sessionMin);
    const startX = e.clientX;
    const startWidth = panel.offsetWidth;
    const scale = winW / win.getBoundingClientRect().width;
    let latest = startWidth, pulled = startWidth;
    const id = e.pointerId;
    handle.setPointerCapture(id);
    root.dataset.dragging = side;

    const onMove = (ev: PointerEvent) => {
      if (ev.pointerId !== id) return;
      const raw = startWidth + (ev.clientX - startX) * scale * (left ? 1 : -1);
      if (raw === pulled) return;
      pulled = raw;
      latest = Math.round(Math.max(minW, Math.min(maxW, raw)));
      win.style.setProperty(prop, soften(raw, minW, maxW) + "px");
    };
    const onEnd = (ev?: PointerEvent) => {
      if (ev && ev.pointerId !== id) return;
      cleanup.current = null;
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onEnd);
      window.removeEventListener("pointercancel", onEnd);
      handle.removeEventListener("lostpointercapture", onEnd);
      if (ev?.type === "pointerup") {
        onMove(ev);
        // Commit the preference before removing the drag override.
        if (shut && pulled < minW / 2) flushSync(shut);
        else if (latest !== startWidth) flushSync(() => save(latest));
      }
      win.style.removeProperty(prop);
      delete root.dataset.dragging;
    };
    cleanup.current = onEnd;
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onEnd);
    window.addEventListener("pointercancel", onEnd);
    handle.addEventListener("lostpointercapture", onEnd);
  }} />;
}
