import { useState } from "react";
import { ticks, value, type Block, type Vars } from "./core";

type LineBlock = Extract<Block, { type: "line" }>;
/** steps is how finely x is read: by whole numbers where they are enough. */
const steps = ({ from, to }: { from: number; to: number }) =>
  Number.isInteger(from) && Number.isInteger(to) && to - from >= 20 && to - from <= 100 ? to - from : 60;

/** Line plots up to four series over names, or over x for a formula. */
export function Line({ block, vars, say }: { block: LineBlock; vars: Vars; say: (n: number, unit?: string) => string }) {
  const [at, setAt] = useState<number | null>(null);
  const { x } = block;
  const xs = x && !block.labels ? Array.from({ length: steps(x) + 1 }, (_, i) => x.from + (x.to - x.from) * i / steps(x)) : [];
  const names = block.labels ?? xs.map(n => say(Number(n.toPrecision(4))));
  const series = block.series.map(s => ({ name: s.name, values: "y" in s ? xs.map(x => value(s.y, { ...vars, x })) : s.values.map(n => value(n, vars)) }));
  const all = series.flatMap(s => s.values).filter(Number.isFinite);
  const marks = ticks(Math.min(0, ...all), Math.max(0, ...all));
  const low = marks[0], span = marks.at(-1)! - low;
  const left = (i: number) => i / (names.length - 1) * 100;
  const top = (n: number) => 100 - (n - low) / span * 100;
  const path = (values: number[]) => {
    let pen = "M";
    return values.map((n, i) => {
      if (!Number.isFinite(n)) { pen = "M"; return ""; }
      const to = `${pen}${left(i)} ${top(n)}`;
      pen = "L";
      return to;
    }).join("");
  };
  const here = at === null ? null : Math.min(at, names.length - 1);
  // Expose the position of the cursor, including every series at that point.
  // A status inside role="img" is hidden from the accessibility tree.
  const cursor = here ?? 0;
  const reading = [x?.label, names[cursor], ...series.map(s => s.name + " " + say(s.values[cursor], block.unit))].filter(Boolean).join(", ");
  // The names there is room for: the ends, and what is between them evenly.
  const every = Math.max(1, Math.ceil((names.length - 1) / 4));
  const shown = names.map((_, i) => i).filter(i => i === names.length - 1 || i % every === 0 && names.length - 1 - i >= every * 0.6);
  const table = x && !block.labels ? names.map((_, i) => i).filter(i => i % 10 === 0) : names.map((_, i) => i);
  return <figure className="loom-line">
    {series.length > 1 && <figcaption className="loom-legend">{series.map((s, i) =>
      <span key={i}><i data-series={i + 1} />{s.name}</span>)}</figcaption>}
    <div className="loom-plot">
      <div className="loom-y" aria-hidden="true">{marks.map(n => <span key={n} style={{ top: top(n) + "%" }}>{say(n, block.unit)}</span>)}</div>
      <div className="loom-area" tabIndex={0} role="slider" aria-label={series.map(s => s.name).join(", ")}
        aria-valuemin={1} aria-valuemax={names.length} aria-valuenow={cursor + 1} aria-valuetext={reading}
        onFocus={e => { if (e.currentTarget.matches(":focus-visible")) setAt(cursor); }}
        onPointerMove={e => {
          const r = e.currentTarget.getBoundingClientRect();
          setAt(Math.min(names.length - 1, Math.max(0, Math.round((e.clientX - r.left) / r.width * (names.length - 1)))));
        }}
        onPointerLeave={() => setAt(null)} onBlur={() => setAt(null)}
        onKeyDown={e => {
          let next = cursor;
          switch (e.key) {
            case "ArrowLeft": case "ArrowDown": next--; break;
            case "ArrowRight": case "ArrowUp": next++; break;
            case "Home": next = 0; break;
            case "End": next = names.length - 1; break;
            case "Escape": return setAt(null);
            default: return;
          }
          e.preventDefault();
          setAt(Math.min(names.length - 1, Math.max(0, next)));
        }}>
        {marks.map(n => <hr key={n} className={n === 0 ? "zero" : undefined} style={{ top: top(n) + "%" }} />)}
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          {series.map((s, i) => <path key={i} data-series={i + 1} d={path(s.values)} vectorEffect="non-scaling-stroke" />)}
        </svg>
        {here !== null && <>
          <b className="loom-cross" style={{ left: left(here) + "%" }} />
          {series.map((s, i) => Number.isFinite(s.values[here]) &&
            <i key={i} className="loom-dot" data-series={i + 1} style={{ left: left(here) + "%", top: top(s.values[here]) + "%" }} />)}
          <div className="loom-tip" aria-hidden="true" data-side={left(here) > 50 ? "left" : "right"} style={{ left: left(here) + "%" }}>
            <strong>{x?.label ? x.label + " " : ""}{names[here]}</strong>
            {series.map((s, i) => <span key={i}><i data-series={i + 1} />{s.name}<b>{say(s.values[here], block.unit)}</b></span>)}
          </div>
        </>}
      </div>
      <div className="loom-x" aria-hidden="true">{shown.map(i =>
        <span key={i} data-end={i === 0 ? "start" : i === names.length - 1 ? "end" : undefined} style={{ left: left(i) + "%" }}>{names[i]}</span>)}</div>
    </div>
    {x?.label && <div className="loom-axis">{x.label}</div>}
    <table className="loom-hidden"><thead><tr><th>{x?.label ?? ""}</th>{series.map((s, i) => <th key={i}>{s.name}</th>)}</tr></thead>
      <tbody>{table.map(i => <tr key={i}><th>{names[i]}</th>{series.map((s, j) => <td key={j}>{say(s.values[i], block.unit)}</td>)}</tr>)}</tbody></table>
  </figure>;
}
