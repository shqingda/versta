import { failure } from "./errors";

const listeners = new Set<(message: string) => void>();

export function onFailure(listener: (message: string) => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

export function reportFailure(error: unknown) {
  const { message } = failure(error);
  for (const listener of listeners) listener(message);
}

/** Go usually also reports this through app.error. Both feed one toolbar. */
export function act(call: Promise<unknown>): void {
  call.catch(reportFailure);
}
