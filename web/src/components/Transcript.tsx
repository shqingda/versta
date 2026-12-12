import { Code } from "./Code";
import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { Check, ChevronDown, Copy, RotateCcw } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type FileDiff, type Item, type ToolCall } from "../mygo";
import { useView } from "../hooks";
import { toHTML } from "../markdown";
import { act } from "../actions";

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

  const scroller = useRef<HTMLDivElement>(null);
  const stick = useRef(true);
  // Keep to the bottom while the user is there, as new text arrives.
  useLayoutEffect(() => {
    const el = scroller.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  });

  return (
    <div
      className="scroll"
      ref={scroller}
      onScroll={(e) => {
        const el = e.currentTarget;
        stick.current = el.scrollHeight - el.scrollTop - el.clientHeight < 40;
      }}
    >
      <div className="col">
        {tree.top.map((id) => (
          <Node key={id} id={id} kids={tree.kids} />
        ))}
      </div>
    </div>
  );
}

function Node({ id, kids }: { id: string; kids: Map<string, string[]> }) {
  const it = useView((s) => s.items.byId[id]);
  if (!it) return null;
  if (it.kind === "fold") return <Fold item={it} kids={kids} />;
  return <Entry item={it} />;
}

function Fold({ item, kids }: { item: Item; kids: Map<string, string[]> }) {
  // A turn's work and a run of browsing steps start folded.
  const [open, setOpen] = useState(false);
  const children = kids.get(item.id) ?? [];
  return (
    <div className="m-in">
      <button className={`disc ${open ? "" : "shut"}`} onClick={() => setOpen(!open)} aria-expanded={open}>
        <ChevronDown />
        {item.text}
        {item.detail && <span> · {item.detail}</span>}
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>
          <div className="log">
            {children.map((id) => (
              <Node key={id} id={id} kids={kids} />
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}

const Entry = memo(function Entry({ item }: { item: Item }) {
  switch (item.kind) {
    case "user_message":
      return (
        <div className="u m-in m-rise">
          <div>
            {item.text}
            {(item.images ?? 0) > 0 && <span className="img">🖼 × {item.images}</span>}
          </div>
        </div>
      );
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
          <button className="cbtn sm" onClick={() => act(Versta.loadOlder())}>
            {t.loadEarlier()}
          </button>
        </div>
      );
  }
  return null;
});

/** Reply is the model's text; it streams in without motion. */
function Reply({ text, streaming }: { text: string; streaming: boolean }) {
  const html = useMemo(() => toHTML(text), [text]);
  return (
    <div className="a m-in">
      <div dangerouslySetInnerHTML={{ __html: html }} />
      {streaming && <span className="caret" />}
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
        <div>
          <div className="thought">{item.text}</div>
        </div>
      </div>
    </div>
  );
}

function Tool({ tool }: { tool: ToolCall }) {
  const [open, setOpen] = useState(false);
  const live = tool.status === "in_progress" || tool.status === "pending";
  const body = tool.content ?? [];
  const tone = tool.resultTone === "ok" ? "ok" : tool.resultTone === "bad" ? "bad" : "";
  return (
    <div className="m-in">
      <button className={`lrow ${live ? "live" : ""}`} onClick={() => body.length && setOpen(!open)} aria-expanded={body.length ? open : undefined}>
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
      {live && tool.steps && tool.steps.length > 0 && <div className="steps">{tool.steps[tool.steps.length - 1]}</div>}
      {body.length > 0 && (
        <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
          <div>
            {body.map((c, i) =>
              c.type === "diff" && c.diff ? (
                <Diff key={i} diff={c.diff} />
              ) : (
                <div key={i} className="out">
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

/** Diff shows a file's hunks as Go cut them. */
export function Diff({ diff }: { diff: FileDiff }) {
  return (
    <div className="out diff">
      {diff.note && <div className="hh">{diff.note}</div>}
      {diff.hunks.map((h, i) => (
        <div key={i}>
          <div className="hh">{h.header}</div>
          {h.lines.map((l, j) => (
            <div key={j} className={`dl ${l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : ""}`}>
              <span className="n">{l.kind === "add" ? l.new : l.old}</span>
              <span className={l.kind === "add" ? "add" : l.kind === "del" ? "del" : "l3"}>
                {l.kind === "add" ? "+" : l.kind === "del" ? "-" : " "}
              </span>
              <Code text={l.text} toks={l.toks} />
            </div>
          ))}
        </div>
      ))}
      {(diff.truncated ?? 0) > 0 && <div className="hh">… {diff.truncated}</div>}
    </div>
  );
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
      <button className="ib" title={t.copy()} aria-label={t.copy()} onClick={copy}>
        {copied ? <Check /> : <Copy />}
      </button>
      <button className="ib" title={t.retry()} aria-label={t.retry()} onClick={() => act(Versta.retryTurn(item.turnSeq ?? 0))}>
        <RotateCcw />
      </button>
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
  return <span className="r tnum l3">{t.stepSeconds(Math.max(0, Math.floor((now - since) / 1000)))}</span>;
}
