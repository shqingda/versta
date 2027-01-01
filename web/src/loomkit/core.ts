import { marked } from "marked";
import { compile, reserved } from "./expr";
import { fits, limits, references, type Tool } from "./tool";
import { appLimits } from "./appVmLimits";

export { compile, value, type Vars } from "./expr";

/** A number, or arithmetic over the ids of the panel's inputs. */
export type Num = number | string;
export type Tone = "info" | "good" | "warn" | "bad";
export type Series = { name: string; values: Num[] } | { name: string; y: string };

// A project summary needs no generated program. Its data and actions come
// from the host after the user chooses to read the current workspace.
export type AppSpec = { type: "app"; v: 1 } & (
  | { source: string; project?: boolean }
  | { project: true; source?: never }
);

export type Block =
  | AppSpec
  | Tool
  | { type: "text"; text: string }
  | { type: "figure"; icon: string; text: string }
  | { type: "callout"; tone?: Tone; text: string; when?: string }
  | { type: "flow"; labels: string[] }
  | { type: "steps"; items: { title: string; text?: string }[] }
  | { type: "table"; rows: string[][] }
  | { type: "metrics"; items: { label: string; value: Num; unit?: string; note?: string }[] }
  | { type: "bars"; labels: string[]; values: Num[]; unit?: string }
  | { type: "line"; labels?: string[]; x?: { label?: string; from: number; to: number }; series: Series[]; unit?: string }
  /** Without an id a range multiplies the bars after it by 1 to max. */
  | { type: "range"; label: string; max: number; id?: undefined }
  | { type: "range"; id: string; label: string; min?: number; max: number; step?: number; value?: number; unit?: string }
  | { type: "stepper"; id: string; label: string; action?: string; value: number; min: number; max: number; step: number; unit?: string }
  | { type: "number"; id: string; label: string; min?: number; max?: number; step?: number; value?: number; unit?: string }
  | { type: "choice"; id: string; label: string; options: { label: string; value: number }[]; value?: number }
  | { type: "toggle"; id: string; label: string; value?: boolean }
  | { type: "ask"; label: string; text: string }
  | { type: "columns"; columns: Block[][] }
  | { type: "tabs"; labels: string[]; panels: Block[][] };

/** partial is a panel the model is still writing. */
export type Panel = { title: string; blocks: Block[]; partial?: true };

const limit = 24000;
const short = (s: unknown): s is string => typeof s === "string" && !!s.trim() && s.length <= 500;
const maybe = (s: unknown, max = 500) => s === undefined || short(s) && s.length <= max;
const list = (a: unknown, max = 16): a is unknown[] => Array.isArray(a) && a.length > 0 && a.length <= max;
const labels = (a: unknown): a is string[] => list(a) && a.every(short);
const finite = (n: unknown): n is number => typeof n === "number" && Number.isFinite(n) && Math.abs(n) <= 1e12;
const maybeFinite = (n: unknown) => n === undefined || finite(n);
const objects = (a: unknown, max?: number): a is Record<string, unknown>[] => list(a, max) && a.every(x => !!x && typeof x === "object" && !Array.isArray(x));

/** Scope is what a panel names: its inputs, and what its arithmetic asks for. */
type Scope = { ids: Set<string>; asked: Set<string>; app?: boolean };

function num(n: unknown, scope: Scope, x = false): n is Num {
  if (typeof n !== "string") return finite(n);
  const e = compile(n);
  e?.names.forEach(name => { if (!x || name !== "x") scope.asked.add(name); });
  return !!e;
}

// Panel values can be formulas. A running app has already computed its
// values, so a string there is a literal status, branch name, etc.
export function validMetrics(items: unknown, scope?: Scope) {
  return objects(items, 8) && items.every(i => short(i.label) && maybe(i.unit, 16) && maybe(i.note, 200) &&
    (scope ? num(i.value, scope) : finite(i.value) || short(i.value)));
}

/** An id is a name of its own that arithmetic can use. */
function named(id: unknown, scope: Scope) {
  if (typeof id !== "string" || !/^[A-Za-z_]\w{0,31}$/.test(id) || Object.hasOwn(Object.prototype, id) || reserved.has(id) || scope.ids.has(id)) return false;
  scope.ids.add(id);
  return true;
}

function bounded(x: { min?: number; max?: number; step?: number; value?: number; unit?: string }) {
  return maybeFinite(x.min) && maybeFinite(x.max) && maybeFinite(x.value) && maybe(x.unit, 16) &&
    (x.step === undefined || finite(x.step) && x.step > 0) && (x.min ?? -Infinity) < (x.max ?? Infinity) &&
    (x.value === undefined || x.value >= (x.min ?? -Infinity) && x.value <= (x.max ?? Infinity));
}

function validBlock(b: unknown, scope: Scope, nested: boolean): b is Block {
  if (!b || typeof b !== "object" || !("type" in b)) return false;
  const x = b as Block;
  switch (x.type) {
    case "app": {
      if (nested || scope.app || x.v !== 1 || (x.project !== undefined && typeof x.project !== "boolean") ||
          !Object.keys(x).every(k => ["type", "v", "source", "project"].includes(k))) return false;
      if ("source" in x) {
        if (typeof x.source !== "string" || !x.source.trim() || !fits(x.source, appLimits.source)) return false;
      } else if (x.project !== true) return false;
      scope.app = true;
      return true;
    }
    case "tool": {
      const names = references(x);
      if (!names || !fits(JSON.stringify(x), limits.input)) return false;
      for (const name of names) scope.asked.add(name);
      return true;
    }
    case "text": return short(x.text);
    case "figure": return short(x.icon) && x.icon.length <= 12 && short(x.text);
    case "callout": return short(x.text) && (x.tone === undefined || ["info", "good", "warn", "bad"].includes(x.tone)) &&
      (x.when === undefined || typeof x.when === "string" && num(x.when, scope));
    case "flow": return labels(x.labels);
    case "steps": return objects(x.items) && x.items.every(i => short(i.title) && maybe(i.text));
    case "table": return list(x.rows, 60) && x.rows.every(r => labels(r) && r.length === x.rows[0].length);
    case "metrics": return validMetrics(x.items, scope);
    case "bars": return labels(x.labels) && list(x.values) && x.values.length === x.labels.length &&
      x.values.every(n => num(n, scope)) && maybe(x.unit, 16);
    case "line": {
      const points = x.labels;
      if (points !== undefined && !(list(points, 100) && points.length > 1 && points.every(short)) || !maybe(x.unit, 16)) return false;
      if (x.x !== undefined && !(x.x && maybe(x.x.label, 60) && finite(x.x.from) && finite(x.x.to) && x.x.from < x.x.to)) return false;
      return objects(x.series, 4) && x.series.every(s => {
        if (!short(s.name)) return false;
        if ("y" in s) return !!x.x && !points && typeof s.y === "string" && num(s.y, scope, true);
        return !!points && list(s.values, 100) && s.values.length === points.length && s.values.every(n => num(n, scope));
      });
    }
    case "range":
      if (x.id === undefined) return short(x.label) && Number.isInteger(x.max) && x.max >= 2 && x.max <= 1000;
      return named(x.id, scope) && short(x.label) && finite(x.max) && bounded({ ...x, min: x.min ?? 0 });
    case "stepper": return named(x.id, scope) && short(x.label) && maybe(x.action, 80) &&
      finite(x.value) && finite(x.min) && finite(x.max) && finite(x.step) && x.step !== 0 &&
      bounded({ ...x, step: Math.abs(x.step) }) && x.value + x.step !== x.value;
    case "number": return named(x.id, scope) && short(x.label) && bounded(x);
    case "choice": return named(x.id, scope) && short(x.label) && objects(x.options) &&
      x.options.every(o => short(o.label) && finite(o.value)) && (x.value === undefined || x.options.some(o => o.value === x.value));
    case "toggle": return named(x.id, scope) && short(x.label) && (x.value === undefined || typeof x.value === "boolean");
    case "ask": return short(x.label) && x.label.length <= 80 && short(x.text);
    case "columns": return !nested && list(x.columns, 3) && x.columns.every(c => valid(c, scope, true));
    case "tabs": return !nested && labels(x.labels) && list(x.panels) &&
      x.labels.length === x.panels.length && x.panels.every(p => valid(p, scope, true));
    default: return false;
  }
}

const valid = (a: unknown, scope: Scope, nested = false): a is Block[] => list(a, 24) && a.every(b => validBlock(b, scope, nested));

// Worker results may contain only inert content. In particular, they cannot
// introduce new tools, buttons, input controls or expressions on the UI thread.
export function displayBlocks(output: unknown): Block[] | null {
  if (typeof output !== "string" || !fits(output, limits.output)) return null;
  try {
    const data: unknown = JSON.parse(output);
    if (!list(data, 8) || !valid(data, { ids: new Set(), asked: new Set() })) return null;
    for (const b of data) {
      switch (b.type) {
        case "text":
        case "table": break;
        case "bars": if (!b.values.every(finite)) return null; break;
        case "line": if (!b.series.every(s => "values" in s && s.values.every(finite))) return null; break;
        case "metrics": if (!b.items.every(i => finite(i.value))) return null; break;
        default: return null;
      }
    }
    return data;
  } catch { return null; }
}

export function parsePanel(source: string): Panel | undefined {
  if (source.length > limit) return;
  try {
    const data = JSON.parse(source);
    const scope: Scope = { ids: new Set(), asked: new Set() };
    if (short(data?.title) && valid(data.blocks, scope) && [...scope.asked].every(name => scope.ids.has(name)))
      return { title: data.title, blocks: data.blocks };
  } catch { /* Preserve the original code block. */ }
}

/** parsePartial is what a panel still being written shows so far: its finished blocks. */
export function parsePartial(source: string): Panel | undefined {
  if (source.length > limit) return;
  // Cut after the last finished item of a list, and close what is open there.
  const open: string[] = [];
  let quoted = false, cut = -1, closers = "";
  for (let i = 0; i < source.length; i++) {
    const c = source[i];
    if (quoted) {
      if (c === "\\") i++;
      else if (c === '"') quoted = false;
    } else if (c === '"') quoted = true;
    else if (c === "{" || c === "[") {
      // A panel can nest one layout. Bound the cost of reconstructing partial
      // JSON even if the stream sends an arbitrarily deep tree instead.
      if (open.length >= 16) return;
      open.push(c === "{" ? "}" : "]");
    }
    else if (c === "}" || c === "]") {
      if (open.pop() !== c) return;
      if (open.at(-1) !== "]") continue;
      cut = i + 1;
      closers = [...open].reverse().join("");
    }
  }
  if (cut < 0) return;
  try {
    const data = JSON.parse(source.slice(0, cut) + closers);
    if (!short(data?.title) || !Array.isArray(data.blocks)) return;
    const scope: Scope = { ids: new Set(), asked: new Set() };
    // Only the last block may be there in part.
    const bad = data.blocks.findIndex((b: unknown) => !validBlock(b, scope, false));
    if (bad >= 0 && bad < data.blocks.length - 1) return;
    const blocks: Block[] = bad < 0 ? data.blocks : data.blocks.slice(0, -1);
    if (blocks.length && blocks.length <= 24) return { title: data.title, blocks, partial: true };
  } catch { /* Nothing to show yet. */ }
}

// Only top-level, closed fences in assistant messages are eligible. While the
// message streams, a last panel shows the blocks it has; null has none yet.
export function parts(text: string, streaming = false): (string | Panel | null)[] {
  if (!/^```(?:loomkit|versta-ui)/m.test(text)) return [text];
  const result: (string | Panel)[] = [];
  let md = "";
  let hasApp = false;
  const tokens = marked.lexer(text);
  for (const token of tokens) {
    if (token.type === "code" && (token.lang === "loomkit" || token.lang === "versta-ui") &&
        /^```(?:loomkit|versta-ui)[ \t]*\n/.test(token.raw)) {
      if (!/\n```[ \t]*\n*$/.test(token.raw)) {
        // Hide the wire format only while it can still become a panel.
        if (streaming && token === tokens.at(-1) && token.text.length <= limit) return [...result, md, parsePartial(token.text) ?? null];
        md += token.raw;
        continue;
      }
      const panel = parsePanel(token.text);
      if (panel) {
        if (panel.blocks.some(b => b.type === "app")) {
          // The host binds capabilities to the whole message, never to an arbitrary subpanel.
          if (hasApp) return [text];
          hasApp = true;
        }
        result.push(md, panel);
        md = "";
        continue;
      }
    }
    md += token.raw;
  }
  return result.length ? [...result, md] : [text];
}

export function scaled(values: number[], factor: number) {
  return values.map(n => Number((n * factor).toPrecision(12)));
}

/** ticks are up to n+2 round numbers from low to high and past both. */
export function ticks(low: number, high: number, n = 3): number[] {
  if (low === high) { low = Math.min(0, low); high = Math.max(0, high) || 1; }
  const raw = (high - low) / n;
  const by = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map(m => m * by).find(s => s >= raw * 0.999) ?? raw;
  const out: number[] = [];
  for (let i = Math.floor(low / step + 1e-9); ; i++) {
    out.push(Number((i * step).toPrecision(12)));
    if (i * step >= high - step * 1e-9 || out.length > 12) return out;
  }
}
