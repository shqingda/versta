import { displayBlocks, validMetrics, type Block } from "./core";
import { isDrawing, type Drawing } from "./appDrawing";
import { within, appLimits } from "./appVmLimits";

type Control = { id: string; label: string; disabled?: boolean } & (
  | { type: "button"; selected?: boolean }
  | { type: "input"; value: string; multiline?: boolean }
  | { type: "toggle"; value: boolean }
  | { type: "select"; value: string; options: string[] }
  | { type: "range"; value: number; min: number; max: number; step?: number }
);
type Content = Extract<Block, { type: "text" | "bars" | "line" | "metrics" | "table" }>;
export type AppNode = Control | Content | Drawing | { type: "row" | "stack" | "grid"; children: AppNode[] };
export type AppFrame = { state: unknown; view: AppNode[]; draft?: string };
export type AppEvent =
  | { type: "init" | "refresh" | "inputs" }
  | { type: "click"; id: string }
  | { type: "change"; id: string; value: string | boolean | number };

function label(s: unknown): s is string {
  return typeof s === "string" && !!s.trim() && s.length <= 160;
}

const finite = (n: unknown): n is number => typeof n === "number" && Number.isFinite(n) && Math.abs(n) <= 1e12;

// Data crossing out of the VM is untrusted. Never spread a guest object onto a DOM element.
// All interactions below are local events, never commands, links, permissions or status changes.
export function readFrame(json: string | null): AppFrame | undefined {
  if (!within(json, appLimits.output)) return;
  let count = 0;
  const ids = new Set<string>();
  function claim(id: string) {
    if (typeof id !== "string" || !/^[a-zA-Z][a-zA-Z0-9_-]{0,47}$/.test(id) || ids.has(id)) return false;
    ids.add(id);
    return true;
  }
  function valid(nodes: AppNode[], depth = 0): boolean {
    if (!Array.isArray(nodes) || !nodes.length || depth > 6) return false;
    return nodes.every(n => {
      if (++count > 96 || !n || typeof n !== "object") return false;
      switch (n.type) {
        case "row": case "stack": case "grid": return valid(n.children, depth + 1);
        case "drawing": return isDrawing(n) && n.items.every(item => item.id === undefined || claim(item.id));
        case "metrics": return validMetrics(n.items);
        case "text": case "bars": case "line": case "table":
          return !!displayBlocks(JSON.stringify([n]));
        default:
          if (!claim(n.id) || !label(n.label) || (n.disabled !== undefined && typeof n.disabled !== "boolean")) return false;
          switch (n.type) {
            case "button": return n.selected === undefined || typeof n.selected === "boolean";
            case "input": return typeof n.value === "string" && n.value.length <= 2048 &&
              (n.multiline === undefined || typeof n.multiline === "boolean");
            case "toggle": return typeof n.value === "boolean";
            case "select": return Array.isArray(n.options) && n.options.length <= 64 && n.options.every(label) &&
              n.options.includes(n.value) && new Set(n.options).size === n.options.length;
            case "range": return finite(n.min) && finite(n.max) && n.min < n.max && finite(n.value) &&
              n.min <= n.value && n.value <= n.max && (n.step === undefined || finite(n.step) && n.step > 0);
            default: return false;
          }
      }
    });
  }
  try {
    const result = JSON.parse(json);
    if (!result || !valid(result.view) || Object.keys(result).some(k => !["view", "state", "draft"].includes(k))) return;
    const state = result.state ?? {};
    if (!within(JSON.stringify(state), appLimits.state)) return;
    if (result.draft !== undefined && !within(result.draft, 4096)) return;
    return { state, view: result.view, draft: result.draft?.trim() || undefined };
  } catch { return; }
}
