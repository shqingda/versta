import { useEffect, useState } from "react";

export type Mark = "run" | "done" | "fail" | "wait" | "skip" | "ask" | "pause";

const cuts = "M3.7 3.2h2.2l-3.1 9.6H.6zm4 0h2.7l-3.1 9.6H4.6zm4.5 0h3.3l-3.1 9.6H9.1z";

/** The wordmark and the run glyph share a forward cut. */
export function VerstaMark() {
  return <svg className="versta-mark" viewBox="0 0 86 16" fill="currentColor" role="img" aria-label="Versta">
    <path d={cuts} />
    <g transform="translate(23 3.2) skewX(-15)" fillRule="evenodd">
      <path d="M0 0h3.1l2.1 6.5L7.6 0h3.2L6.7 9.6H3.3z"/>
      <path d="M12 0h8.4v2.2H15v1.5h4.5v2.1H15v1.6h5.4v2.2H12z"/>
      <path d="M22.5 0h6.3q3.4 0 3.4 3.1 0 2.3-2.2 3l2.5 3.5H29l-2.2-3.2h-1.4v3.2h-2.9zm2.9 2.2v2h2.8q1 0 1-1t-1-1z"/>
      <path d="M43.1 0v2.2h-5.5q-.8 0-.8.7t.8.7h2.8q3.1 0 3.1 2.9 0 3.1-3.4 3.1h-6.3V7.3h5.9q.8 0 .8-.7t-.8-.7h-2.8q-3.1 0-3.1-2.9t3.4-3z"/>
      <path d="M44.6 0h9.7v2.4H51v7.2h-3V2.4h-3.4z"/>
      <path d="M53 9.6 57.1 0h3.5l4.1 9.6h-3.2l-.7-1.8h-4l-.7 1.8zm4.6-3.9H60l-1.2-3z"/>
    </g>
  </svg>;
}

/** 一套状态图形，都不动：在动的只有对话里正在做的那一步。步骤、计划、子任务、后台命令和侧栏都用它。旁边没有文字说明时带上 label。 */
export function State({ mark, label }: { mark: Mark; label?: string }) {
  const says = label ? { role: "img", "aria-label": label } : { "aria-hidden": true };
  return (
    <svg className={`mark is-${mark}`} viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" {...says}>
      {mark === "run" && <path d={cuts} fill="currentColor" stroke="none" />}
      {mark === "done" && <path d="m3.6 8.5 2.9 2.9 5.9-6.6" />}
      {mark === "fail" && <><circle cx="8" cy="8" r="5.6" /><path d="M8 5.2v3.3M8 10.8v.01" /></>}
      {mark === "wait" && <circle cx="8" cy="8" r="5" />}
      {mark === "skip" && <><circle cx="8" cy="8" r="5" /><path d="M6 8h4" /></>}
      {mark === "pause" && <><circle cx="8" cy="8" r="5.6" /><path d="M6.6 6.2v3.6M9.4 6.2v3.6" /></>}
      {mark === "ask" && <><circle cx="8" cy="8" r="6.4" fill="currentColor" stroke="none" /><path className="cut" d="M6.3 6.5c0-1 .75-1.7 1.75-1.7s1.7.65 1.7 1.55c0 1.2-1.7 1.35-1.7 2.65M8.05 11.2v.01" /></>}
    </svg>
  );
}

export function RunningIndicator() {
  return <span className="running-indicator" aria-hidden><span className="spin" /><State mark="run" /></span>;
}

const ROUND = 2 * Math.PI * 6;

/** 做完了多少，一个小圆环。 */
export function Ring({ part, paused }: { part: number; paused?: boolean }) {
  return (
    <svg className={`ring ${paused ? "paused" : ""}`} viewBox="0 0 16 16" fill="none" strokeWidth="2" aria-hidden>
      <circle cx="8" cy="8" r="6" className="track" />
      {part > 0 && <circle cx="8" cy="8" r="6" className="fill" strokeLinecap="round" strokeDasharray={ROUND} strokeDashoffset={ROUND * (1 - part)} transform="rotate(-90 8 8)" />}
    </svg>
  );
}

/** 正在走的时间，从 since（Unix 毫秒）算起，全应用一种写法：3:13。Go 的 view.clock 写法相同。 */
export function Clock({ since, className = "tnum", pad = false }: { since: number; className?: string; pad?: boolean }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  const value = clock((now - since) / 1000);
  return <span role="timer" className={className}>{pad ? value.padStart(5, "0") : value}</span>;
}

export function clock(seconds: number) {
  const s = Math.max(0, Math.floor(seconds)), m = Math.floor(s / 60);
  const two = (n: number) => String(n).padStart(2, "0");
  return m >= 60 ? `${Math.floor(m / 60)}:${two(m % 60)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}
