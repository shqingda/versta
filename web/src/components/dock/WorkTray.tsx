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
    if (box.isConnected && at.isConnected && at.moveBefore) {
      at.moveBefore(box, null);
    } else {
      const active = document.activeElement;
      const field = active instanceof HTMLTextAreaElement && box.contains(active) ? active : null;
      const selection = field && { start: field.selectionStart, end: field.selectionEnd, dir: field.selectionDirection, top: field.scrollTop };
      at.append(box);
      if (active instanceof HTMLElement && box.contains(active)) active.focus({ preventScroll: true });
      if (field && selection) {
        field.setSelectionRange(selection.start, selection.end, selection.dir);
        field.scrollTop = selection.top;
      }
    }
    // 面板本身已经在动，换位置时不再展开或收起一遍清单。
    box.querySelector(".task-card > .m-fold")?.getAnimations().forEach(a => a.cancel());
    if (box.contains(document.activeElement) && document.activeElement?.closest(".queue-edit")) {
      document.activeElement.scrollIntoView({ block: "nearest" });
    }
  }, [side, box]);
  return <div ref={home}>{createPortal(children, box)}</div>;
}
