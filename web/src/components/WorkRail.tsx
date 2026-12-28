import { usePresence } from "@versta/ui";
import { type Ref, useLayoutEffect, useRef } from "react";
import { bi } from "../prefs";
import { Contents } from "./Overview";

/**
 * 右侧的工作栏：上面是执行计划和排队的消息（由 WorkTray 搬进 slot），概览打开时接在下面，
 * 两样东西不抢同一块地方。
 */
export function WorkRail({ open, overview, slot }: { open: boolean; overview: boolean; slot: Ref<HTMLDivElement> }) {
  const rail = usePresence<true, HTMLElement>(open || null);
  if (!rail.shown) return null;
  return (
    <aside className="work-rail" ref={rail.ref} aria-label={bi("计划和排队消息", "Plan and queue")} inert={rail.hidden} data-leaving={rail.hidden || undefined}>
      <div ref={slot} />
      {open && overview && <RailOverview />}
    </aside>
  );
}

function RailOverview() {
  const ref = useRef<HTMLDivElement>(null);
  // 刚打开时可能在计划下面看不见的地方。
  useLayoutEffect(() => { ref.current?.scrollIntoView({ block: "nearest" }); }, []);
  return <div className="overview" ref={ref}><Contents /></div>;
}
