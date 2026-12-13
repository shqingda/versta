import { ArrowDown } from "lucide-react";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { ToolButton, ToolGroup } from "@versta/ui";
import { Node } from "./Entries";
import { Jump, useJump, useMatchHighlight } from "./jump";
import { computeWindow, ESTIMATE_PX, VIRTUALIZE_THRESHOLD } from "./window";

/**
 * 会话记录，按 Go 给的顺序显示。带 parent 的条目放进对应的折叠组，
 * 折叠组开没开只影响显示，所以状态留在页面。
 * 这里管滚动：贴住底部、跳到指定条目，以及长会话只挂载看得见的部分。
 */
export function Transcript() {
  const items = useView((s) => s.items);
  const order = items?.order ?? [];
  // 按折叠组归好子条目，顺序不变。
  const tree = useMemo(() => {
    const kids = new Map<string, string[]>();
    const top: string[] = [];
    for (const id of order) {
      const it = items!.byId[id];
      if (!it) continue;
      if (it.parent) {
        const list = kids.get(it.parent) ?? [];
        list.push(id);
        kids.set(it.parent, list);
      } else top.push(id);
    }
    return { kids, top };
  }, [order, items]);

  const currentId = useView((s) => s.current?.id);
  const jump = useJump();
  const { request } = jump;
  const handled = useRef<number | undefined>(undefined);
  const scroller = useRef<HTMLDivElement>(null);
  const [away, setAway] = useState(false);
  const stick = useRef(true);
  const heights = useRef(new Map<string, number>());
  const [viewport, setViewport] = useState({ top: 0, height: 800 });

  useLayoutEffect(() => {
    setAway(false);
    heights.current.clear();
    stick.current = true;
    setViewport((prev) => (prev.top === 0 ? prev : { ...prev, top: 0 }));
  }, [currentId]);

  const [revision, remeasure] = useState(0);
  const resized = useRef(false);
  const virtualized = tree.top.length > VIRTUALIZE_THRESHOLD;
  const win = useMemo(() => {
    if (!virtualized) return { start: 0, end: tree.top.length, topPad: 0, bottomPad: 0 };
    // 还没量过滚动位置时，贴底就从末尾开始算。
    const totalEst = tree.top.reduce((acc, id) => acc + (heights.current.get(id) ?? ESTIMATE_PX), 0);
    // 要跳到的条目可能离得很远，先把它附近挂载出来才能滚过去。
    if (jump.top && request !== handled.current) {
      const index = tree.top.indexOf(jump.top);
      if (index >= 0) {
        const y = tree.top.slice(0, index).reduce((sum, key) => sum + (heights.current.get(key) ?? ESTIMATE_PX), 0);
        return computeWindow(tree.top, heights.current, y, viewport.height);
      }
    }
    const effectiveTop = stick.current ? Math.max(0, totalEst - viewport.height) : viewport.top;
    return computeWindow(tree.top, heights.current, effectiveTop, viewport.height);
  }, [revision, tree.top, virtualized, viewport.top, viewport.height, jump.top, request]);

  const measure = useCallback((id: string, el: HTMLDivElement | null) => {
    if (!el) return;
    const h = el.offsetHeight;
    if (h > 0 && heights.current.get(id) !== h) {
      heights.current.set(id, h);
      resized.current = true;
    }
  }, []);

  // 用户停在底部时，新内容到来后继续贴底。
  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    if (resized.current) {
      resized.current = false;
      remeasure(n => n + 1);
    }
    const target = el.querySelector<HTMLElement>("[data-jump]");
    if (target && request !== handled.current) {
      handled.current = request;
      stick.current = false;
      target.scrollIntoView({ block: "center" });
      setAway(el.scrollHeight - el.scrollTop - el.clientHeight >= 40);
      setViewport({ top: el.scrollTop, height: el.clientHeight });
    } else if (stick.current) el.scrollTop = el.scrollHeight;
  });

  useMatchHighlight(scroller, jump, win.start, win.end);

  const visible = tree.top.slice(win.start, win.end);

  // 打开会话时已有的内容直接显示，之后新增的才带入场动画。
  // 长会话滚动时会不断挂载旧条目，所以不加动画。
  const [live, setLive] = useState<string>();
  const drawn = visible.length > 0;
  useEffect(() => {
    if (!currentId || !drawn) return;
    let id = requestAnimationFrame(() => {
      id = requestAnimationFrame(() => setLive(currentId));
    });
    return () => cancelAnimationFrame(id);
  }, [currentId, drawn]);

  return (
    <>
    <div
      className="scroll" tabIndex={0} role="region" aria-label={t.conversation()}
      ref={scroller}
      onScroll={(e) => {
        const el = e.currentTarget;
        stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
        setAway(!stick.current);
        if (virtualized) {
          setViewport((prev) =>
            Math.abs(prev.top - el.scrollTop) > 40 || prev.height !== el.clientHeight
              ? { top: el.scrollTop, height: el.clientHeight || 800 }
              : prev,
          );
        }
      }}
    >
      <div className={`col ${!virtualized && live === currentId ? "live" : ""}`}>
        {win.topPad > 0 && <div style={{ height: win.topPad }} aria-hidden />}
        <Jump.Provider value={jump}>
        {visible.map((id) =>
          virtualized ? (
            <div key={id} ref={(el) => measure(id, el)}>
              <Node id={id} kids={tree.kids} />
            </div>
          ) : (
            <Node key={id} id={id} kids={tree.kids} />
          ),
        )}
        </Jump.Provider>
        {win.bottomPad > 0 && <div style={{ height: win.bottomPad }} aria-hidden />}
      </div>
    </div>
    {away && <div className="to-bottom">
      <ToolGroup><ToolButton title={t.scrollToBottom()} onClick={() => {
        const el = scroller.current!;
        stick.current = true;
        setAway(false);
        setViewport({ top: el.scrollHeight, height: el.clientHeight });
      }}><ArrowDown /></ToolButton></ToolGroup>
    </div>}
    </>
  );
}
