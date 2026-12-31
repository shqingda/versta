import { value, type Vars } from "./expr";
import { fits, limits, requestFor, scalar, type Tool } from "./tool";

// No capabilities are passed in: labels, finite numbers and parsed arithmetic
// are the entire language. The only output is inert display data.
export function execute(request: string): string | null {
  if (!fits(request, limits.input)) return null;
  try {
    const { tool, values }: { tool: Tool; values: Vars } = JSON.parse(request);
    if (requestFor(tool, values) !== request) return null;
    const arena = new Float64Array(limits.cells);
    const vectors = new Map<string, Float64Array>();
    let used = 0, remaining = limits.operations;
    const evaluate = (source: string) => {
      if (--remaining < 0) throw Error("budget");
      const result = value(source, values);
      if (!scalar(result)) throw Error("range");
      return result;
    };
    for (const step of tool.steps) {
      if ("value" in step) {
        values[step.id] = evaluate(step.value);
        continue;
      }
      const list = typeof step.over === "string" ? vectors.get(step.over)! : step.over;
      const count = typeof list === "number" ? list : list.length;
      const start = used;
      if ("reduce" in step) values.acc = step.initial;
      for (let i = 0; i < count; i++) {
        values.x = typeof list === "number" ? i + 1 : list[i];
        if ("reduce" in step) values.acc = evaluate(step.reduce);
        else if (!step.where || evaluate(step.where)) {
          if (used >= arena.length) return null;
          arena[used++] = evaluate(step.map);
        }
      }
      if ("reduce" in step) values[step.id] = values.acc;
      else vectors.set(step.id, arena.subarray(start, used));
    }
    const blocks = [];
    for (const out of tool.outputs) {
      if (out.when && !evaluate(out.when)) continue;
      switch (out.type) {
        case "text": blocks.push({ type: "text", text: out.text }); break;
        case "metrics":
          blocks.push({ type: "metrics", items: out.items.map(i => ({ ...i, value: evaluate(i.value) })) });
          break;
        case "bars":
        case "line": {
          const points = [...vectors.get(out.values)!];
          if (!points.length || (out.type === "line" && points.length < 2) || (out.type === "bars" && points.length > 16)) return null;
          const labels = out.labels ?? points.map((_, i) => String(i + 1));
          if (labels.length !== points.length) return null;
          blocks.push(out.type === "bars" ? { type: "bars", labels, values: points, unit: out.unit } :
            { type: "line", labels, series: [{ name: out.name, values: points }], unit: out.unit });
          break;
        }
        case "table": {
          const columns = out.columns.map(c => vectors.get(c.values)!);
          const size = columns[0].length;
          if (size > 59 || columns.some(c => c.length !== size)) return null;
          const rows = [out.columns.map(c => c.label)];
          for (let i = 0; i < size; i++) rows.push(columns.map(c => String(c[i])));
          blocks.push({ type: "table", rows });
          break;
        }
      }
    }
    if (!blocks.length) return null;
    const output = JSON.stringify(blocks);
    return fits(output, limits.output) ? output : null;
  } catch {
    return null;
  }
}
