import { useState, type KeyboardEvent } from "react";
import { composing } from "../keys";
import "./appDrawing.css";

// No CSS, URL references, generated element names or generated attributes.
const colors = {
  ink: "var(--label)", muted: "var(--label2)", surface: "var(--bg)", soft: "var(--fill2)",
  edge: "var(--edge)", accent: "var(--tint)", good: "var(--green)", warn: "var(--orange)",
  bad: "var(--red)", none: "none",
};
type Color = keyof typeof colors;
type Item = {
  label?: string; id?: string; selected?: boolean;
  fill?: Color; stroke?: Color; strokeWidth?: number;
} & (
  | { type: "rect"; x: number; y: number; width: number; height: number; rx?: number }
  | { type: "circle"; cx: number; cy: number; r: number }
  | { type: "line"; x1: number; y1: number; x2: number; y2: number }
  | { type: "path"; d: string }
  | { type: "text"; x: number; y: number; text: string; size?: number; anchor?: "start" | "middle" | "end" }
);
export type Drawing = { type: "drawing"; label: string; width: number; height: number; items: Item[] };

function plain(o: unknown): o is Record<string, unknown> {
  return !!o && typeof o === "object" && (Object.getPrototypeOf(o) === Object.prototype || Object.getPrototypeOf(o) === null);
}
const within = (n: unknown, min: number, max: number): n is number => typeof n === "number" && n >= min && n <= max;
const label = (s: unknown): s is string => typeof s === "string" && s.length <= 180 && !!s.trim() &&
  !/[\u0000-\u001f\u007f-\u009f\u202a-\u202e\u2066-\u2069]/.test(s);
const paint = (c: unknown) => c === undefined || typeof c === "string" && Object.hasOwn(colors, c);
const defaults = (type: string) => type === "path" || type === "line"
  ? { fill: "none", stroke: "ink" } as const : { fill: "ink", stroke: "none" } as const;

// Absolute commands only. Keeping all control points in the view box also
// bounds the Bézier curves. Count repeated coordinate groups as segments.
function pathSegments(d: string, width: number, height: number) {
  if (!d.startsWith("M") || d.length > 2048 || /[^MLHVQCZ0-9., \n\r\t]/.test(d)) return 0;
  let segments = 0;
  for (const part of d.split(/(?=[MLHVQCZ])/)) {
    const cmd = part[0];
    const args = part.slice(1).trim().replace(/\s+/g, " ");
    if (cmd === "Z") {
      if (args) return 0;
      segments++;
    } else {
      const arity = cmd === "H" || cmd === "V" ? 1 : cmd === "C" ? 6 : cmd === "Q" ? 4 : 2;
      const values = args.split(/ ?, ?| /);
      if (values.length % arity) return 0;
      for (const [index, value] of values.entries()) {
        const vertical = cmd === "V" || (cmd !== "H" && index % 2 === 1);
        if (!/^(?:\d+\.?\d*|\.\d+)$/.test(value) || +value > (vertical ? height : width)) return 0;
      }
      segments += values.length / arity;
    }
    if (segments > 128) return 0;
  }
  return segments > 1 ? segments : 0;
}

const common = ["type", "id", "label", "selected", "fill", "stroke", "strokeWidth"];
const geometry = {
  rect: ["x", "y", "width", "height", "rx"], circle: ["cx", "cy", "r"],
  line: ["x1", "y1", "x2", "y2"], path: ["d"], text: ["x", "y", "text", "size", "anchor"],
};

export function isDrawing(value: unknown): value is Drawing {
  if (!plain(value) || value.type !== "drawing" || !label(value.label) ||
      Object.keys(value).some(k => !["type", "label", "width", "height", "items"].includes(k))) return false;
  const { width, height, items } = value;
  if (!within(width, 48, 1200) || !Number.isInteger(width) || !within(height, 32, 720) ||
      !Number.isInteger(height) || !Array.isArray(items) || !items.length || items.length > 128) return false;
  const ids = new Set<string>();
  let remaining = 1024;
  for (const item of items) {
    if (!plain(item) || typeof item.type !== "string" || !Object.hasOwn(geometry, item.type)) return false;
    const allowed = geometry[item.type as keyof typeof geometry];
    if (Object.keys(item).some(k => !common.includes(k) && !allowed.includes(k)) ||
        !paint(item.fill) || !paint(item.stroke) ||
        (item.strokeWidth !== undefined && !within(item.strokeWidth, .5, 6)) ||
        (item.label !== undefined && !label(item.label))) return false;
    if (item.id !== undefined) {
      if (typeof item.id !== "string" || !/^[A-Za-z][A-Za-z0-9_-]{0,47}$/.test(item.id) ||
          !label(item.label) || ids.has(item.id) || ids.size >= 32) return false;
      ids.add(item.id);
    }
    if (item.selected !== undefined && (!item.id || typeof item.selected !== "boolean")) return false;
    const base = defaults(item.type);
    if ((item.stroke ?? base.stroke) === "none" && (item.type === "line" || (item.fill ?? base.fill) === "none")) return false;

    switch (item.type) {
      case "rect":
        if (!within(item.x, 0, width) || !within(item.y, 0, height) ||
            !within(item.width, .1, width - item.x) || !within(item.height, .1, height - item.y) ||
            (item.rx !== undefined && !within(item.rx, 0, Math.min(item.width, item.height) / 2))) return false;
        break;
      case "circle":
        if (!within(item.cx, 0, width) || !within(item.cy, 0, height) ||
            !within(item.r, .1, Math.min(item.cx, item.cy, width - item.cx, height - item.cy))) return false;
        break;
      case "line":
        if (!within(item.x1, 0, width) || !within(item.x2, 0, width) ||
            !within(item.y1, 0, height) || !within(item.y2, 0, height)) return false;
        break;
      case "path": {
        const count = typeof item.d === "string" ? pathSegments(item.d, width, height) : 0;
        if (!count || (remaining -= count) < 0) return false;
        break;
      }
      case "text":
        if (!label(item.text) || !within(item.x, 0, width) || !within(item.y, 0, height) ||
            (item.size !== undefined && !within(item.size, 9, 36)) ||
            (item.anchor !== undefined && item.anchor !== "start" && item.anchor !== "middle" && item.anchor !== "end")) return false;
        break;
    }
  }
  return true;
}

function shape(item: Item) {
  const base = defaults(item.type);
  const paint = {
    fill: colors[item.fill ?? base.fill],
    stroke: colors[item.stroke ?? base.stroke],
    strokeWidth: item.strokeWidth ?? 1.5,
  };
  switch (item.type) {
    case "rect": return <rect {...paint} x={item.x} y={item.y} width={item.width} height={item.height} rx={item.rx} />;
    case "circle": return <circle {...paint} cx={item.cx} cy={item.cy} r={item.r} />;
    case "line": return <line {...paint} x1={item.x1} y1={item.y1} x2={item.x2} y2={item.y2} />;
    case "path": return <path {...paint} d={item.d} />;
    case "text": return <text {...paint} x={item.x} y={item.y} fontSize={item.size ?? 13} textAnchor={item.anchor}>{item.text}</text>;
  }
}

export function AppDrawing({ drawing, onSelect }: { drawing: Drawing; onSelect: (id: string) => void }) {
  const [active, setActive] = useState<string>();
  const actions = drawing.items.filter(item => item.id);
  const stop = actions.find(item => item.id === active) ?? actions.find(item => item.selected) ?? actions[0];
  function keyDown(e: KeyboardEvent<SVGGElement>, id: string) {
    if (composing(e.nativeEvent) || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return;
    const i = actions.findIndex(item => item.id === id);
    const count = actions.length;
    let to: number;
    switch (e.key) {
      case "Enter": case " ": to = i; break;
      case "ArrowRight": case "ArrowDown": to = (i + 1) % count; break;
      case "ArrowLeft": case "ArrowUp": to = (i + count - 1) % count; break;
      case "Home": to = 0; break;
      case "End": to = count - 1; break;
      default: return;
    }
    e.preventDefault();
    e.stopPropagation();
    if (e.key === "Enter" || e.key === " ") {
      if (!e.repeat) onSelect(id);
    } else {
      e.currentTarget.ownerSVGElement?.querySelectorAll<SVGGElement>("g[role=button]")[to]?.focus();
    }
  }
  return <svg className="loom-drawing" viewBox={`0 0 ${drawing.width} ${drawing.height}`}
    width={drawing.width} height={drawing.height} role={actions.length ? "group" : "img"} aria-label={drawing.label}>
    <title>{drawing.label}</title>
    {drawing.items.map((item, i) => {
      const id = item.id;
      const content = <>{item.label && <title>{item.label}</title>}{shape(item)}</>;
      return id ? <g key={id} role="button" tabIndex={item === stop ? 0 : -1}
        aria-label={item.label} aria-pressed={item.selected} onFocus={() => setActive(id)}
        onClick={() => onSelect(id)} onKeyDown={e => keyDown(e, id)}>{content}</g> :
        <g key={i} pointerEvents={actions.length ? "none" : undefined}>{content}</g>;
    })}
  </svg>;
}
