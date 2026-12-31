/**
 * leavePageRoom keeps the end of a previewed page clear of the composer, which
 * floats over the panel when files fill the window. The room is part of the
 * page and has the color the page ends in, so that there is one scroll and no
 * blank strip under it.
 */
export function leavePageRoom(frame: HTMLIFrameElement) {
  const doc = frame.contentDocument;
  const win = frame.closest<HTMLElement>(".win");
  if (!doc?.body || !win) return () => {};
  const root = doc.documentElement;
  const style = doc.head.appendChild(doc.createElement("style"));
  let last = "";
  const fit = () => {
    // Read the resolved length on the frame. --foot itself is a calc()
    // when the composer is open, and changes as a draft grows.
    const dock = parseFloat(getComputedStyle(frame).scrollPaddingBottom) || 0;
    const key = [dock, frame.clientWidth, frame.clientHeight, doc.body.offsetHeight].join();
    if (key === last) return;
    last = key;
    const top = root.scrollTop;
    const atEnd = top > 0 && root.scrollHeight - root.clientHeight - top <= 1;
    style.textContent = "";
    const end = root.scrollHeight;
    if (dock) style.textContent = `html::after{content:"";position:absolute;left:0;top:${end - 1}px;width:100%;height:${dock + 1}px;pointer-events:none;background:${endColor(doc, end)}}`;
    root.scrollTop = atEnd ? root.scrollHeight : top;
  };
  fit();
  const sizes = new ResizeObserver(fit);
  sizes.observe(frame);
  sizes.observe(doc.body);
  const layout = new MutationObserver(fit);
  layout.observe(win, { attributes: true, attributeFilter: ["class", "style", "data-tuck"] });
  return () => {
    sizes.disconnect();
    layout.disconnect();
  };
}

/** endColor is the fill of the full-width part a page ends with; none when that is the page's own background. */
function endColor(doc: Document, end: number) {
  const view = doc.defaultView!;
  const width = doc.documentElement.clientWidth;
  let color = "transparent";
  let at: Element | undefined = doc.body;
  while (at) {
    at = [...at.children].findLast((el) => {
      const r = el.getBoundingClientRect();
      return r.width >= width - 1 && Math.abs(r.bottom + view.scrollY - end) <= 1;
    });
    const fill = at && view.getComputedStyle(at).backgroundColor;
    if (fill && !/^rgba\(.*, 0\)$|^transparent$/.test(fill)) color = fill;
  }
  return color;
}
