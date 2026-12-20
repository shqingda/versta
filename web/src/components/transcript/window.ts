
/** 最外层条目超过这个数，才只挂载看得见的部分。 */
export const VIRTUALIZE_THRESHOLD = 80;

export const ESTIMATE_PX = 88;

const OVERSCAN = 10;

/**
 * 算出该挂载哪一段 [start, end)，以及上下各留多高的空白。
 * 没量过的条目先按估计高度算，挂载后会用真实高度重算。
 */
export function computeWindow(
  ids: string[],
  heights: Map<string, number>,
  scrollTop: number,
  viewportHeight: number,
): { start: number; end: number; topPad: number; bottomPad: number } {
  const n = ids.length;
  if (n <= VIRTUALIZE_THRESHOLD) {
    return { start: 0, end: n, topPad: 0, bottomPad: 0 };
  }
  const vh = viewportHeight > 0 ? viewportHeight : 800;
  let y = 0;
  let start = 0;
  while (start < n) {
    const h = heights.get(ids[start]!) ?? ESTIMATE_PX;
    if (y + h >= scrollTop) break;
    y += h;
    start++;
  }
  const visStart = Math.max(0, start - OVERSCAN);
  // y already includes everything before start. Back out just the overscan.
  let topPad = y;
  for (let i = visStart; i < start; i++) topPad -= heights.get(ids[i]!) ?? ESTIMATE_PX;

  let end = start;
  let bottomY = y;
  const limit = scrollTop + vh;
  while (end < n && bottomY < limit) {
    bottomY += heights.get(ids[end]!) ?? ESTIMATE_PX;
    end++;
  }
  const visEnd = Math.min(n, end + OVERSCAN);
  let bottomPad = 0;
  for (let i = visEnd; i < n; i++) bottomPad += heights.get(ids[i]!) ?? ESTIMATE_PX;

  return { start: visStart, end: visEnd, topPad, bottomPad };
}
