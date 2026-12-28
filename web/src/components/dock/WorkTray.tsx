import { type ReactNode, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";

/**
 * 计划和排队的消息，平时在输入框上方，展开计划时在右侧一栏（side）。
 * 两处是同一个节点搬来搬去，正在编辑的排队消息和焦点都不会丢。
 */
export function WorkTray({ side, children }: { side: HTMLElement | null; children: ReactNode }) {
  const home = useRef<HTMLDivElement>(null);
  const [box] = useState(() => document.createElement("div"));
  useLayoutEffect(() => {
    const at = side ?? home.current;
    if (!at || box.parentElement === at) return;
    const active = document.activeElement;
    at.append(box);
    if (active instanceof HTMLElement && box.contains(active)) active.focus({ preventScroll: true });
  }, [side, box]);
  return <div ref={home}>{createPortal(children, box)}</div>;
}
