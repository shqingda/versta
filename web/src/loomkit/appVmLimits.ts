export const appLimits = {
  source: 16 * 1024,
  input: 32 * 1024,
  state: 12 * 1024,
  output: 64 * 1024,
  workers: 2,
  idle: 1500,
  timeout: 2000,
  evaluation: 150,
  heap: 4 * 1024 * 1024,
  stack: 256 * 1024,
};

export type AppInput = { state: unknown; event: unknown; inputs: Record<string, number>; project: unknown };
export type AppRequest = { source: string; input: string };
export type AppJob = AppRequest & { id: number };

export function within(value: unknown, cap: number): value is string {
  return typeof value === "string" && value.length <= cap && new TextEncoder().encode(value).length <= cap;
}
