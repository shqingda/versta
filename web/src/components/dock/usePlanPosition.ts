import { useEffect, useLayoutEffect, useRef } from "react";
import type { TaskView } from "../../mygo";

/** 只在同一份清单上前进一行时滑动。手动滚开后，让用户继续读原处。 */
export function usePlanPosition(task: TaskView, open: boolean, rail: boolean) {
  const list = useRef<HTMLDivElement>(null);
  const last = useRef<{ index: number; rows: TaskView["rows"]; rail: boolean }>(undefined);
  useLayoutEffect(() => {
    const rows = list.current;
    const bar = rows?.querySelector<HTMLElement>(".plan-now");
    const row = rows?.querySelector<HTMLElement>('[aria-current="step"]');
    const prev = last.current;
    last.current = open ? { index: task.now, rows: task.rows, rail } : undefined;
    if (!rows || !bar || !open || !row) return;
    const adjacent = prev && prev.rail === rail && prev.index >= 0 && prev.index + 1 === task.now
      && prev.rows.length === task.rows.length && prev.rows.every((r, i) => r.text === task.rows[i]?.text);
    const measure = (animate: boolean) => {
      const translate = `0px ${row.offsetTop}px`, height = row.offsetHeight + "px";
      if (bar.style.translate === translate && bar.style.height === height) return;
      bar.classList.toggle("advance", animate && !bar.getAnimations().length);
      bar.style.translate = translate;
      bar.style.height = height;
    };
    measure(!!adjacent);
    const observer = new ResizeObserver(() => measure(false));
    observer.observe(rows);
    observer.observe(row);
    return () => observer.disconnect();
  }, [open, rail, task.now, task.rows]);
  // 两个滚动容器各自记住读到的位置，等 WorkTray 把原节点移过去再对齐。
  const positions = useRef({ side: 0, dock: 0 });
  const follow = useRef(true);
  useEffect(() => {
    const rows = list.current;
    const box = rail ? rows?.closest<HTMLElement>(".work-rail") : rows?.parentElement;
    if (!open || !box || !rows) return;
    const key = rail ? "side" : "dock";
    if (!box.querySelector(".queue-edit:focus-within")) box.scrollTop = positions.current[key];
    const remember = () => {
      positions.current[key] = box.scrollTop;
      const bounds = box.getBoundingClientRect();
      const row = rows.querySelector('[aria-current="step"]')?.getBoundingClientRect();
      follow.current = !!row && row.top >= bounds.top - 1 && row.bottom <= bounds.bottom + 1;
    };
    box.addEventListener("scroll", remember);
    return () => box.removeEventListener("scroll", remember);
  }, [open, rail]);

  useEffect(() => {
    const rows = list.current;
    const box = rail ? rows?.closest<HTMLElement>(".work-rail") : rows?.parentElement;
    if (!open || !box || !follow.current || document.querySelector(".queue-edit") || window.getSelection()?.toString()) return;
    const rect = rows?.querySelector('[aria-current="step"]')?.getBoundingClientRect();
    if (!rect) return;
    const bounds = box.getBoundingClientRect();
    const delta = rect.top < bounds.top ? rect.top - bounds.top : Math.max(0, rect.bottom - bounds.bottom);
    if (delta) box.scrollTop += delta;
  }, [open, rail, task.now]);
  return list;
}
