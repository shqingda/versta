// A row that another session's news just moved must not take the click that
// was on its way to what stood there before.

/** For this long after it moved, a row takes no click of the mouse. */
const SETTLE = 500;
const moved = new Map<string, number>();

/** rowTops is where each session of the list is now. */
export function rowTops(): Map<string, number> {
  const tops = new Map<string, number>();
  for (const el of document.querySelectorAll<HTMLElement>(".sb .ses[data-session]")) tops.set(el.dataset.session!, el.getBoundingClientRect().top);
  return tops;
}

/** rowsMoved takes the places before and after the list changed. */
export function rowsMoved(before: Map<string, number>, after: Map<string, number>, now = performance.now()) {
  for (const [id, at] of moved) if (now - at >= SETTLE) moved.delete(id);
  for (const [id, top] of after) if (Math.abs(top - (before.get(id) ?? Infinity)) > 4) moved.set(id, now);
}

/** settling is the row having just moved to where it is. */
export function settling(id: string, now = performance.now()): boolean {
  return now - (moved.get(id) ?? -Infinity) < SETTLE;
}
