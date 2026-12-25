// answering: whether what the user types is for the request waiting above the
// composer. A request that comes up under someone's hands must not take the
// key or the words meant for something else.

/** Without typing for this long, the user has seen what came up. */
const PAUSE = 1500;
/** Nobody reads a card and starts to type sooner than this. */
const GLANCE = 400;

let shown = "";
let shownAt = 0;
let seen = "";
let typedAt = -Infinity;

/** showRequest says which request is up now, "" for none. */
export function showRequest(id: string, now = performance.now()) {
  if (id === shown) return;
  shown = id;
  shownAt = now;
  seen = "";
}

/** typed is the text of the composer changing under the user's hands. */
export function typed(now = performance.now()) {
  if (shown && now - typedAt >= PAUSE && now - shownAt >= GLANCE) seen = shown;
  typedAt = now;
}

/** typing is the user being in the middle of writing. */
export function typing(now = performance.now()): boolean {
  return now - typedAt < PAUSE;
}

/** answered is the request that words sent now answer, "" for none. */
export function answered(now = performance.now()): string {
  return shown && (seen === shown || !typing(now)) ? shown : "";
}
