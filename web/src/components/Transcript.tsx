import { CopyButton, Button, IconButton } from "./UI";
import { Diff } from "./Code";
import { createContext, useContext, memo, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ToolButton, ToolGroup } from "./Tools";
import { ArrowDown, Check, ChevronDown, Copy, RotateCcw, Undo2 } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type Item, type ToolCall } from "../mygo";
import { useView } from "../hooks";
import { Reply } from "./Reply";
import { act } from "../actions";

/** Sessions with more top-level items than this render only the visible window. */
export const VIRTUALIZE_THRESHOLD = 80;
const ESTIMATE_PX = 88;
const OVERSCAN = 10;
const Jump = createContext<{ id?: string; request?: number; ancestors: Set<string> }>({ ancestors: new Set() });

/**
 * computeWindow returns the [start, end) slice of ids to mount for a viewport
 * [scrollTop, scrollTop + viewportHeight] along with top and bottom spacer heights.
 */
export function computeWindow(
  ids: string[],
  heights: Map<string, number>,
  scrollTop: number,
  viewportHeight: number,
): { start: number; end: number; topPad: number; bottomPad: number } {
  const n = ids.length;
  if (n <= VIRTUALIZE_THRESHOLD) {
    return { start: 0, end: n, topPad: 0, bottomPad: 0 };
  }
  const vh = viewportHeight > 0 ? viewportHeight : 800;
  let y = 0;
  let start = 0;
  while (start < n) {
    const h = heights.get(ids[start]!) ?? ESTIMATE_PX;
    if (y + h >= scrollTop) break;
    y += h;
    start++;
  }
  const visStart = Math.max(0, start - OVERSCAN);
  let topPad = 0;
  for (let i = 0; i < visStart; i++) topPad += heights.get(ids[i]!) ?? ESTIMATE_PX;

  let end = start;
  let bottomY = y;
  const limit = scrollTop + vh;
  while (end < n && bottomY < limit) {
    bottomY += heights.get(ids[end]!) ?? ESTIMATE_PX;
    end++;
  }
  const visEnd = Math.min(n, end + OVERSCAN);
  let bottomPad = 0;
  for (let i = visEnd; i < n; i++) bottomPad += heights.get(ids[i]!) ?? ESTIMATE_PX;

  return { start: visStart, end: visEnd, topPad, bottomPad };
}

/**
 * Transcript shows the open session's items in the order Go gives them.
 * Items with a parent are shown inside that fold; whether a fold is open is
 * the page's own state, as it only changes what is shown.
 */
export function Transcript() {
  const items = useView((s) => s.items);
  const order = items?.order ?? [];
  // Children by fold, in order.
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
  const id = useView((s) => s.current?.jumpId);
  const query = useView((s) => s.current?.find?.query.trim());
  const request = useView((s) => s.current?.jumpRequest);
  const jump = useMemo(() => {
    const ancestors = new Set<string>();
    let top = id;
    while (top && items?.byId[top]?.parent) {
      top = items.byId[top]!.parent!;
      ancestors.add(top);
    }
    return { id, request, ancestors, top };
  }, [id, request, items]);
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
    // When sticking to the bottom before first scroll measurement, anchor at the end.
    const totalEst = tree.top.reduce((acc, id) => acc + (heights.current.get(id) ?? ESTIMATE_PX), 0);
    // Mount the destination even when it is far outside the current window.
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

  // Keep to the bottom while the user is there, as new text arrives.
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

  useLayoutEffect(() => {
    const target = scroller.current?.querySelector("[data-jump]");
    if (!target || !query || !CSS.highlights) return;
    // Rendered Markdown can split a word across several text nodes.
    const nodes = document.createTreeWalker(target, NodeFilter.SHOW_TEXT);
    const ranges = new Highlight();
    const expression = new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "giu");
    for (const match of (target.textContent ?? "").matchAll(expression)) {
      const range = new Range();
      let start = match.index, end = start + match[0].length;
      nodes.currentNode = target;
      while (nodes.nextNode()) {
        const node = nodes.currentNode;
        const length = node.textContent?.length ?? 0;
        if (start >= 0 && start < length) range.setStart(node, start);
        if (end <= length) {
          range.setEnd(node, end);
          ranges.add(range);
          break;
        }
        start -= length;
        end -= length;
      }
    }
    CSS.highlights.set("session-match", ranges);
    return () => { CSS.highlights.delete("session-match"); };
  }, [query, request, id, win.start, win.end]);

  const visible = tree.top.slice(win.start, win.end);

  // What the session had when opened is there at once; only what comes
  // after enters with motion. Long sessions mount lines as they scroll, so
  // those stay still.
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

function Node({ id, kids }: { id: string; kids: Map<string, string[]> }) {
  const it = useView((s) => s.items.byId[id]);
  const jump = useContext(Jump);
  if (!it) return null;
  if (it.kind === "fold") {
    const reveal = jump.ancestors.has(id);
    return <Fold key={reveal ? jump.request : 0} item={it} kids={kids} reveal={reveal} />;
  }
  if (jump.id === id) return <div data-jump><Entry item={it} /></div>;
  return <Entry item={it} />;
}

function Fold({ item, kids, reveal }: { reveal: boolean; item: Item; kids: Map<string, string[]> }) {
  // A turn's work and a run of browsing steps start folded; do not mount
  // closed children until the user opens the fold.
  const [open, setOpen] = useState(reveal);
  const [mounted, setMounted] = useState(reveal);
  const toggle = () => {
    if (!mounted) setMounted(true);
    setOpen((v) => !v);
  };
  const children = kids.get(item.id) ?? [];
  return (
    <div className="m-in">
      <button className={`disc ${open ? "" : "shut"}`} onClick={toggle} aria-expanded={open}>
        <ChevronDown />
        {item.text}
        {item.detail && <span> · {item.detail}</span>}
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>
          {mounted && (
            <div className="log">
              {children.map((id) => (
                <Node key={id} id={id} kids={kids} />
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

const Entry = memo(function Entry({ item }: { item: Item }) {
  switch (item.kind) {
    case "user_message":
      return <UserMessage item={item} />;
    case "agent_message":
      return <Reply text={item.text ?? ""} streaming={!!item.streaming} />;
    case "agent_thought":
      return <Thought item={item} />;
    case "tool_call":
      return item.tool ? <Tool tool={item.tool} /> : null;
    case "notice":
      return <div className={`notice m-in ${item.tone ?? ""}`}>{item.text}</div>;
    case "turn_summary":
      return item.summary ? (
        <div className="chgline m-in">
          <span>{item.summary.text}</span>
          {item.summary.paths && <code className="ell">{item.summary.paths}</code>}
          {item.summary.reverted ? null : (
            <>
              <span className="add">+{item.summary.added}</span>
              <span className="del">−{item.summary.removed}</span>
            </>
          )}
          <span className="grow" />
          <button className="link" onClick={() => act(Versta.showInspector(true, "session"))}>
            {t.reviewChanges()}
          </button>
        </div>
      ) : null;
    case "turn_actions":
      return <TurnActions item={item} />;
    case "older":
      return (
        <div className="older">
          <Button small onClick={() => act(Versta.loadOlder())}>
            {t.loadEarlier()}
          </Button>
        </div>
      );
  }
  return null;
});

/** UserMessage renders the user's bubble with hover actions (time, copy, rewind). */
function UserMessage({ item }: { item: Item }) {
  const [copied, setCopied] = useState(false);
  const busy = useView((s) => !!s.composer?.busy);
  const copy = () => {
    navigator.clipboard
      .writeText(item.text ?? "")
      .then(() => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      })
      .catch(() => {});
  };
  return (
    <div className="u m-in m-rise">
      <div className="ubub">
        {item.text}
        {(item.images ?? 0) > 0 && <span className="img">🖼 × {item.images}</span>}
      </div>
      <div className="uacts">
        {item.detail && <span className="t">{item.detail}</span>}
        <IconButton type="button" title={t.copy()} aria-label={t.copy()} onClick={copy}>
          {copied ? <Check /> : <Copy />}
        </IconButton>
        {(item.turnSeq ?? 0) > 0 && (
          <IconButton type="button" title={t.rewind()} aria-label={t.rewind()} disabled={busy} onClick={() => act(Versta.rewindTurn(item.turnSeq!))}>
            <Undo2 />
          </IconButton>
        )}
      </div>
    </div>
  );
}

function Thought({ item }: { item: Item }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="m-in">
      <button className={`disc ${open ? "" : "shut"}`} onClick={() => setOpen(!open)} aria-expanded={open}>
        <ChevronDown />
        {item.streaming ? <span className="spin" /> : null}
        {item.streaming ? t.thinkingNow() : item.detail ? t.thoughtFor(item.detail) : t.thinking()}
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>{open && <div className="thought">{item.text}</div>}</div>
      </div>
    </div>
  );
}

function Tool({ tool }: { tool: ToolCall }) {
  const [open, setOpen] = useState(false);
  const [mounted, setMounted] = useState(false);
  const live = tool.status === "in_progress" || tool.status === "pending";
  const session = useView(s => s.current?.id);
  const body = tool.content ?? [];
  const tone = tool.resultTone === "ok" ? "ok" : tool.resultTone === "bad" ? "bad" : "";
  const toggle = () => {
    if (!body.length) return;
    if (!mounted) setMounted(true);
    setOpen((v) => !v);
  };
  return (
    <div className="m-in">
      <div className="tool-line">
      <button className={`lrow ${live ? "live" : ""}`} onClick={toggle} aria-expanded={body.length ? open : undefined}>
        {live && <span className="spin" />}
        <span className="v">{tool.title}</span>
        {tool.target && <span className="o ell">{tool.target}</span>}
        {live && tool.since ? <Seconds since={tool.since} /> : null}
        {/* The spinner turns into the result. */}
        {!live && (
          <span key={tool.status} className={`r m-swap ${tone}`}>
            {result(tool)}
          </span>
        )}
      </button>
      {tool.command && <CopyButton title={t.copyCommand()} text={tool.command} />}
      {tool.path && <CopyButton title={t.copyPath()} text={tool.path} />}
      </div>
      {live && tool.steps && tool.steps.length > 0 && <div className="steps">{tool.steps[tool.steps.length - 1]}</div>}
      {body.length > 0 && (
        <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
          <div>
            {mounted &&
              body.map((c, i) =>
                c.type === "diff" && c.diff ? (
                  <Diff key={i} diff={c.diff} />
                ) : (
                  <div key={i} className="out">
                    <CopyButton title={t.copyOutput()} text={tool.outputKey != null && session
                      ? () => Versta.toolOutput(session, tool.outputKey!) : c.text ?? ""} />
                    <pre>{c.text}</pre>
                  </div>
                ),
              )}
          </div>
        </div>
      )}
    </div>
  );
}

function result(tool: ToolCall) {
  const diff = tool.content?.find((c) => c.diff)?.diff;
  if (diff) {
    return (
      <>
        <span className="add">+{diff.added}</span> <span className="del">−{diff.removed}</span>
      </>
    );
  }
  return tool.result ?? "";
}

/** TurnActions sits under the last reply: copy it, retry the turn, and when it ended. */
function TurnActions({ item }: { item: Item }) {
  const [copied, setCopied] = useState(false);
  const copy = () =>
    navigator.clipboard.writeText(item.text ?? "").then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  return (
    <div className="acts m-in">
      <IconButton title={t.copy()} aria-label={t.copy()} onClick={copy}>
        {copied ? <Check /> : <Copy />}
      </IconButton>
      <IconButton title={t.retry()} aria-label={t.retry()} onClick={() => act(Versta.retryTurn(item.turnSeq ?? 0))}>
        <RotateCcw />
      </IconButton>
      {item.detail && <span className="t">{item.detail}</span>}
    </div>
  );
}

/** Seconds counts how long a running step has taken: " · 12 秒". */
function Seconds({ since }: { since: number }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  return <span className="r tnum l2">{t.stepSeconds(Math.max(0, Math.floor((now - since) / 1000)))}</span>;
}
