import { useEffect, useState } from "react";

export type Mark = "run" | "done" | "fail" | "wait" | "skip" | "ask" | "pause";

/** 一套状态图形，都不动：在动的只有对话里正在做的那一步。步骤、计划、子任务、后台命令和侧栏都用它。旁边没有文字说明时带上 label。 */
export function State({ mark, label }: { mark: Mark; label?: string }) {
  const says = label ? { role: "img", "aria-label": label } : { "aria-hidden": true };
  return (
    <svg className={`mark is-${mark}`} viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" {...says}>
      {mark === "run" && <><circle cx="8" cy="8" r="5.6" /><path d="M5.6 8v.01M8 8v.01M10.4 8v.01" /></>}
      {mark === "done" && <path d="m3.6 8.5 2.9 2.9 5.9-6.6" />}
      {mark === "fail" && <><circle cx="8" cy="8" r="5.6" /><path d="M8 5.2v3.3M8 10.8v.01" /></>}
      {mark === "wait" && <circle cx="8" cy="8" r="5" />}
      {mark === "skip" && <><circle cx="8" cy="8" r="5" /><path d="M6 8h4" /></>}
      {mark === "pause" && <><circle cx="8" cy="8" r="5.6" /><path d="M6.6 6.2v3.6M9.4 6.2v3.6" /></>}
      {mark === "ask" && <><circle cx="8" cy="8" r="6.4" fill="currentColor" stroke="none" /><path className="cut" d="M6.3 6.5c0-1 .75-1.7 1.75-1.7s1.7.65 1.7 1.55c0 1.2-1.7 1.35-1.7 2.65M8.05 11.2v.01" /></>}
    </svg>
  );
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
export function Clock({ since, className = "tnum" }: { since: number; className?: string }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  return <span className={className}>{clock((now - since) / 1000)}</span>;
}

export function clock(seconds: number) {
  const s = Math.max(0, Math.floor(seconds)), m = Math.floor(s / 60);
  const two = (n: number) => String(n).padStart(2, "0");
  return m >= 60 ? `${Math.floor(m / 60)}:${two(m % 60)}:${two(s % 60)}` : `${m}:${two(s % 60)}`;
}
