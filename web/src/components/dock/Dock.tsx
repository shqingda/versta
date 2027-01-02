import { useVerticalSpring } from "@versta/ui";
import { useLayoutEffect } from "react";
import { useView } from "../../hooks";
import { AnswerCard } from "../AnswerCard";
import { Queue, RestBar, SideCard, TaskCard } from "./Cards";
import { Composer } from "./Composer";
import { Pickers } from "./Pickers";
import { useTuck } from "./Tuck";
import { WorkTray } from "./WorkTray";
import { DOCK_RESIZE } from "../transcript/useAutoScroll";

/**
 * 会话页底部的一整块：待回答的卡片、排队的提问、输入框和下方的选项。
 * 它把自己的高度写进 --dock-h，会话记录据此在底部留出空间。
 * 计划展开并且旁边放得下时，计划和排队的消息搬到右侧的工作栏（rail）。
 * 面板放大时收起来，只留等用户处理的卡片和输入框，见 useTuck。
 */
export function Dock({ tall = false, centered = false, rail = null, onRail }: {
  tall?: boolean; centered?: boolean; rail?: HTMLElement | null; onRail?: () => void;
}) {
  const task = useView(s => s.composer?.task);
  const session = useView(s => s.current?.id);
  const ref = useVerticalSpring(centered, session);
  const tuck = useTuck(ref);
  const away = !!tuck && !tuck.open;
  useLayoutEffect(() => {
    const el = ref.current;
    const main = el?.closest<HTMLElement>(".win");
    if (!el || !main) return;
    const measure = () => {
      main.style.setProperty("--dock-h", `${el.offsetHeight}px`);
      main.dispatchEvent(new Event(DOCK_RESIZE));
    };
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return (
    <div className="dock" ref={ref}>
      <div className="dcol">
        <div className="tucks" inert={away}>
          <SideCard />
          <AnswerCard away={away} />
          <WorkTray side={rail}>
            {task && (!tuck || task.review) && <TaskCard task={task} rail={!!rail} onRail={onRail} key={JSON.stringify([session, task.id])} />}
            {!tuck && <Queue rail={!!rail} key={session} />}
          </WorkTray>
          {!tuck && <RestBar key={`rest-${session}`} />}
        </div>
        <Composer tuck={tuck} />
        <div className="tucks" inert={away}><Pickers tall={tall} brief={!!tuck} /></div>
      </div>
    </div>
  );
}
