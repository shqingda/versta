import { ArrowDown } from "lucide-react";
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { ToolButton, ToolGroup, reducedMotion, usePresence } from "@versta/ui";
import { Node } from "./Entries";
import { Jump, useJump, useMatchHighlight } from "./jump";
import { computeWindow, ESTIMATE_PX, VIRTUALIZE_THRESHOLD } from "./window";
import { useMessageTree } from "./MessageTree";
import { useAutoScroll } from "./useAutoScroll";
import { useMessageMeasure } from "./useMessageMeasure";

/**
 * 会话记录，按 Go 给的顺序显示。带 parent 的条目放进对应的折叠组，
 * 折叠组开没开只影响显示，所以状态留在页面。
 * 这里管滚动：贴住底部、跳到指定条目，以及长会话只挂载看得见的部分。
 */
export function Transcript({ firstSend = false }: { firstSend?: boolean }) {
  const currentId = useView(s => s.current?.id);
  return <MessageList key={currentId} currentId={currentId} firstSend={firstSend} />;
}

function MessageList({ currentId, firstSend }: { currentId?: string; firstSend: boolean }) {
  const tree = useMessageTree();
  const { pin, pinnedTop, scroller, content, away, setAway, stick, viewport, setViewport } = useAutoScroll();
  const { heights, measure, revision } = useMessageMeasure();
  const released = useRef(false); // wheeled up from the bottom, and not down since
  const jump = useJump();
  const { request } = jump;
  const handled = useRef<number | undefined>(undefined);
  const virtualized = tree.top.length > VIRTUALIZE_THRESHOLD;
  const win = useMemo(() => {
    if (!virtualized) return { start: 0, end: tree.top.length, topPad: 0, bottomPad: 0 };
    // 还没量过滚动位置时，贴底就从末尾开始算。
    const totalEst = stick.current ? tree.top.reduce((acc, id) => acc + (heights.current.get(id) ?? ESTIMATE_PX), 0) : 0;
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

  // 用户停在底部时，新内容到来后继续贴底。
  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    const target = el.querySelector<HTMLElement>("[data-jump]");
    if (target && request !== handled.current) {
      handled.current = request;
      stick.current = false;
      target.scrollIntoView({ block: jump.id?.startsWith("plan:") ? "start" : "center" });
      setAway(el.scrollHeight - el.scrollTop - el.clientHeight >= 40);
      setViewport({ top: el.scrollTop, height: el.clientHeight });
    } else if (stick.current) pin(el);
  });

  useMatchHighlight(scroller, jump, win.start, win.end);

  const bottom = usePresence(away ? true : null);
  const lastTop = useRef(tree.top);
  useLayoutEffect(() => {
    const prev = lastTop.current;
    lastTop.current = tree.top;
    if (!virtualized || !stick.current || !prev.length || tree.top.length <= prev.length ||
        tree.top[prev.length - 1] !== prev.at(-1) || reducedMotion()) return;
    const added = new Set(tree.top.slice(prev.length));
    content.current?.querySelectorAll<HTMLElement>("[data-row]").forEach(row => {
      if (added.has(row.dataset.row!)) row.animate(
        [{ opacity: 0, transform: "translateY(4px)" }, { opacity: 1, transform: "none" }],
        { duration: 180, easing: "ease-out" });
    });
  }, [tree.top, virtualized]);
  const visible = tree.top.slice(win.start, win.end);

  // LoomKit owns the selection. A click on the title or the submit button
  // doesn't change it, so it must not keep that row alive.
  const retained = useRef(new Set<string>());
  const remember = (event: React.SyntheticEvent<HTMLDivElement>) => {
    const target = event.target;
    if (!(target instanceof Element) || !target.closest("section.loom-panel")) return;
    if (event.type === "click" && !target.closest("button[aria-pressed]")) return;
    const id = event.currentTarget.dataset.row;
    if (id) retained.current.add(id);
  };
  const topIds = useMemo(() => new Set(tree.top), [tree.top]);
  useLayoutEffect(() => {
    for (const id of retained.current) if (!topIds.has(id)) retained.current.delete(id);
    for (const id of heights.current.keys()) if (!topIds.has(id)) heights.current.delete(id);
  }, [topIds, heights]);
  const offscreen = [...retained.current].filter(id => !visible.includes(id) && topIds.has(id));

  // 打开会话时已有的内容直接显示，之后新增的才带入场动画。
  // 长会话滚动时会不断挂载旧条目，所以不加动画。
  const [live, setLive] = useState<string | undefined>(firstSend ? currentId : undefined);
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
      onWheel={(e) => {
        // The first notch up is already the user's: a growing card or reply
        // must not pull them back while they are still close to the bottom.
        if (e.deltaY < 0 && e.currentTarget.scrollTop > 0) {
          stick.current = false;
          released.current = true;
        } else if (e.deltaY > 0) released.current = false;
      }}
      onScroll={(e) => {
        const el = e.currentTarget;
        // A lazy reply can grow between our scroll write and its scroll event.
        // Only an actual move away from the written position breaks the pin.
        if (stick.current && el.scrollTop === pinnedTop.current) {
          if (el.scrollHeight - el.scrollTop - el.clientHeight >= 40) pin(el);
        } else stick.current = !released.current && el.scrollHeight - el.scrollTop - el.clientHeight < 40;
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
      <div ref={content} className={`col ${!virtualized && live === currentId ? "live" : ""}`}>
        {win.topPad > 0 && <div style={{ height: win.topPad }} aria-hidden />}
        <Jump.Provider value={jump}>
        {[...visible, ...offscreen].map((id, index) =>
          virtualized ? (
            <div key={id} data-row={id} ref={measure} hidden={index >= visible.length}
              onChangeCapture={remember} onClickCapture={remember}>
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
    {bottom.shown && <div ref={bottom.ref} className="to-bottom m-swap" inert={bottom.hidden} data-leaving={bottom.hidden || undefined}>
      <ToolGroup><ToolButton title={t.scrollToBottom()} onClick={() => {
        const el = scroller.current!;
        stick.current = true;
        released.current = false;
        setAway(false);
        setViewport({ top: el.scrollHeight, height: el.clientHeight });
      }}><ArrowDown /></ToolButton></ToolGroup>
    </div>}
    </>
  );
}
