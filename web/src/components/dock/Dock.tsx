import { useLayoutEffect, useRef } from "react";
import { useView } from "../../hooks";
import { AnswerCard } from "../AnswerCard";
import { Queue, SideCard, TaskCard } from "./Cards";
import { Composer } from "./Composer";
import { Pickers } from "./Pickers";

/**
 * 会话页底部的一整块：待回答的卡片、排队的提问、输入框和下方的选项。
 * 它把自己的高度写进 --dock-h，会话记录据此在底部留出空间。
 */
export function Dock({ tall = false }: { tall?: boolean }) {
  const task = useView(s => s.composer?.task);
  const ref = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const el = ref.current;
    const main = el?.closest<HTMLElement>(".win");
    if (!el || !main) return;
    const ro = new ResizeObserver(() => main.style.setProperty("--dock-h", `${el.offsetHeight}px`));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return (
    <div className="dock" ref={ref}>
      <div className="dcol">
        <SideCard />
        <AnswerCard />
        {task && <TaskCard task={task} key={task.id} />}
        <Queue />
        <Composer tall={tall} />
        <Pickers tall={tall} />
      </div>
    </div>
  );
}
