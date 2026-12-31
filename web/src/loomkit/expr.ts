// Arithmetic a panel may hold, over the values of its inputs. It is parsed
// here rather than evaluated as code: numbers, names, + - * / %, comparisons,
// parentheses and the functions below are all there is.
export type Vars = Record<string, number>;
export type Expr = { run(vars: Vars): number; names: string[] };

const functions: Record<string, [min: number, max: number, run: (...n: number[]) => number]> = {
  min: [1, 16, Math.min],
  max: [1, 16, Math.max],
  round: [1, 2, (n, digits = 0) => {
    const by = 10 ** Math.min(Math.max(Math.trunc(digits), 0), 9);
    return Math.round(Number((n * by).toPrecision(15))) / by;
  }],
  floor: [1, 1, Math.floor],
  ceil: [1, 1, Math.ceil],
  abs: [1, 1, Math.abs],
  sqrt: [1, 1, Math.sqrt],
  pow: [2, 2, Math.pow],
  if: [3, 3, (test, yes, no) => test ? yes : no],
};
/** Names an input cannot take: functions, and the variable of a plotted formula. */
export const reserved = new Set([...Object.keys(functions), "x"]);

const levels: Record<string, (a: number, b: number) => number>[] = [
  { "==": (a, b) => +(a === b), "!=": (a, b) => +(a !== b), "<=": (a, b) => +(a <= b), ">=": (a, b) => +(a >= b), "<": (a, b) => +(a < b), ">": (a, b) => +(a > b) },
  { "+": (a, b) => a + b, "-": (a, b) => a - b },
  { "*": (a, b) => a * b, "/": (a, b) => a / b, "%": (a, b) => a % b },
];
const known = new Map<string, Expr | undefined>();

/** compile parses source; undefined when it is not an expression. */
export function compile(source: string): Expr | undefined {
  if (known.has(source)) return known.get(source);
  let parsed: Expr | undefined;
  try { parsed = parse(source); } catch { /* not one */ }
  if (known.size >= 500) known.clear();
  known.set(source, parsed);
  return parsed;
}

function parse(source: string): Expr {
  if (source.length > 200) throw Error("too long");
  const tokens = source.match(/\d+(?:\.\d+)?|\.\d+|[A-Za-z_]\w*|[=!<>]=|[-+*/%<>(),]|\S/g) ?? [];
  const names = new Set<string>();
  let at = 0;
  const next = (want: string) => { if (tokens[at++] !== want) throw Error("expected " + want); };
  type Run = Expr["run"];
  function binary(level: number, depth: number): Run {
    if (level === levels.length) return unary(depth);
    let left = binary(level + 1, depth);
    for (;;) {
      const op = Object.hasOwn(levels[level], tokens[at] ?? "") && levels[level][tokens[at]];
      if (!op) return left;
      at++;
      const a = left, b = binary(level + 1, depth);
      left = vars => op(a(vars), b(vars));
    }
  }
  function unary(depth: number): Run {
    if (depth > 20) throw Error("too deep");
    const token = tokens[at++];
    if (token === "-") {
      const of = unary(depth + 1);
      return vars => -of(vars);
    }
    if (token === "(") {
      const inner = binary(0, depth + 1);
      next(")");
      return inner;
    }
    if (/^[.\d]/.test(token ?? "")) {
      const n = Number(token);
      return () => n;
    }
    if (!/^[A-Za-z_]/.test(token ?? "")) throw Error("unexpected token");
    if (tokens[at] !== "(") {
      names.add(token);
      return vars => Object.hasOwn(vars, token) ? vars[token] : NaN;
    }
    if (!Object.hasOwn(functions, token)) throw Error("unknown function");
    const [least, most, run] = functions[token];
    const args: Run[] = [];
    next("(");
    do args.push(binary(0, depth + 1)); while (tokens[at] === "," && ++at);
    next(")");
    if (args.length < least || args.length > most) throw Error("wrong number of arguments");
    return vars => run(...args.map(arg => arg(vars)));
  }
  const run = binary(0, 0);
  if (at !== tokens.length) throw Error("trailing text");
  return { run, names: [...names] };
}

/** value is a number, or what an expression comes to; NaN when it has no value. */
export function value(of: number | string, vars: Vars): number {
  const n = typeof of === "number" ? of : compile(of)?.run(vars) ?? NaN;
  return Number.isFinite(n) ? Number(n.toPrecision(12)) : NaN;
}
