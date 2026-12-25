import { getState } from "./store";

/**
 * readingAt is where in the session the user is: the row in the middle of
 * the view, or the prompt nearest above it. on says the middle is on it,
 * and not somewhere below.
 */
export function readingAt(): { id: string; on: boolean } | undefined {
  const scroller = document.querySelector<HTMLElement>('.scroll[role="region"]');
  if (!scroller) return;
  const view = scroller.getBoundingClientRect();
  const top = scroller.scrollTop < 2;
  const bottom = scroller.scrollHeight - scroller.clientHeight - scroller.scrollTop < 2;
  if (top || bottom) {
    // Nothing near an end can reach the middle, so go on from the last jump.
    const state = getState();
    const jumped = scroller.querySelector("[data-jump]")?.getBoundingClientRect();
    if (state?.current?.jumpId && jumped && jumped.bottom > view.top && jumped.top < view.bottom)
      return { id: state.current.jumpId, on: true };
    const last = state?.items.order.at(-1);
    if (bottom && last) return { id: last, on: true };
  }
  const middle = view.top + view.height / 2;
  // A long session mounts only the rows in view, each with its ID.
  const rows = [...scroller.querySelectorAll<HTMLElement>("[data-row]:not([hidden])")];
  const marks = rows.length ? rows : [...scroller.querySelectorAll<HTMLElement>("[data-prompt]")];
  let at: { id: string; on: boolean } | undefined;
  for (const el of marks) {
    const box = el.getBoundingClientRect();
    if (at && box.top > middle) break;
    at = { id: (el.dataset.row ?? el.dataset.prompt)!, on: rows.length > 0 || box.bottom >= middle };
  }
  return at;
}
