import { compile, reserved, type Vars } from "./expr";

// A program is data, never JavaScript. Only the dedicated worker evaluates
// these steps. Both ends check the same closed language and message limits.
type Source = number | number[] | string;
type Step = { id: string } & (
  | { value: string }
  | { over: Source; map: string; where?: string }
  | { over: Source; reduce: string; initial: number }
);
type Output = { when?: string } & (
  | { type: "text"; text: string }
  | { type: "metrics"; items: { label: string; value: string; unit?: string }[] }
  | { type: "bars"; values: string; unit?: string; labels?: string[] }
  | { type: "line"; name: string; values: string; unit?: string; labels?: string[] }
  | { type: "table"; columns: { label: string; values: string }[] }
);
export type Tool = { type: "tool"; v: 1; steps: Step[]; outputs: Output[] };

export const limits = { input: 16 * 1024, output: 16 * 1024, cells: 1024, operations: 2048, ms: 1000 };
export const fits = (s: string, bytes: number) => typeof s === "string" && s.length <= bytes && new TextEncoder().encode(s).length <= bytes;
export const scalar = (x: unknown): x is number => typeof x === "number" && Number.isFinite(x) && Math.abs(x) <= 1e12;
const label = (s: unknown, max = 100) => typeof s === "string" && !!s.trim() && s.length <= max;
const unit = (s: unknown) => s === undefined || label(s, 16);
const list = (a: unknown, max: number) => Array.isArray(a) && a.length > 0 && a.length <= max;
const fields = (o: unknown, allowed: string[]) => !!o && typeof o === "object" && !Array.isArray(o) &&
  Object.keys(o).every(k => allowed.includes(k));
const name = (s: string) => typeof s === "string" && /^[A-Za-z_]\w{0,31}$/.test(s) &&
  !Object.hasOwn(Object.prototype, s) && !reserved.has(s) && s !== "acc";

// Return only the external numeric controls the worker needs. Earlier steps
// are in scope, later steps and self-references are not. No dynamic lookup.
export function references(tool: Tool): string[] | undefined {
  if (!fields(tool, ["type", "v", "steps", "outputs"]) || tool.type !== "tool" || tool.v !== 1 ||
      !list(tool.steps, 24) || !list(tool.outputs, 8)) return;
  const inputs = new Set<string>(), numbers = new Set<string>(), vectors = new Set<string>();
  const expr = (source: string, locals: string[] = []) => typeof source === "string" && source.length <= 200 &&
    compile(source)?.names.every(id => {
      if (locals.includes(id) || numbers.has(id)) return true;
      if (!name(id) || vectors.has(id)) return false;
      inputs.add(id);
      return inputs.size <= 32;
    });
  const sequence = (from: Source) => typeof from === "string" ? vectors.has(from)
    : typeof from === "number" ? Number.isInteger(from) && from >= 1 && from <= 100
    : list(from, 100) && from.every(scalar);
  for (const step of tool.steps) {
    if (!step || typeof step !== "object" || !name(step.id) || numbers.has(step.id) || vectors.has(step.id)) return;
    if ("value" in step) {
      if (!fields(step, ["id", "value"]) || !expr(step.value)) return;
      numbers.add(step.id);
    } else if ("map" in step) {
      if (!fields(step, ["id", "over", "map", "where"]) || !sequence(step.over) ||
          !expr(step.map, ["x"]) || (step.where !== undefined && !expr(step.where, ["x"]))) return;
      vectors.add(step.id);
    } else {
      if (!fields(step, ["id", "over", "reduce", "initial"]) || !sequence(step.over) ||
          !scalar(step.initial) || !expr(step.reduce, ["x", "acc"])) return;
      numbers.add(step.id);
    }
    if (inputs.has(step.id)) return;
  }
  for (const out of tool.outputs) {
    if (!out || typeof out !== "object" || (out.when !== undefined && !expr(out.when))) return;
    const keys = ["type", "when"];
    switch (out.type) {
      case "text":
        if (!fields(out, [...keys, "text"]) || !label(out.text, 500)) return;
        break;
      case "metrics":
        if (!fields(out, [...keys, "items"]) || !list(out.items, 8) ||
          !out.items.every(i => fields(i, ["label", "value", "unit"]) && label(i.label) && expr(i.value) && unit(i.unit))) return;
        break;
      case "table":
        if (!fields(out, [...keys, "columns"]) || !list(out.columns, 8) ||
          !out.columns.every(c => fields(c, ["label", "values"]) && label(c.label) && vectors.has(c.values))) return;
        break;
      case "line":
      case "bars":
        if (out.type === "line") {
          keys.push("name");
          if (!label(out.name)) return;
        }
        if (!fields(out, [...keys, "values", "labels", "unit"]) || !vectors.has(out.values) || !unit(out.unit) ||
          (out.labels !== undefined && !(list(out.labels, out.type === "bars" ? 16 : 100) && out.labels.every(s => label(s))))) return;
        break;
      default: return;
    }
  }
  return [...inputs];
}

export function requestFor(tool: Tool, controls: Vars): string | undefined {
  const names = references(tool);
  if (!names) return;
  const values: Vars = {};
  for (const id of names) {
    if (!Object.hasOwn(controls, id) || !scalar(controls[id])) return;
    values[id] = controls[id];
  }
  const request = JSON.stringify({ tool, values });
  return fits(request, limits.input) ? request : undefined;
}
