import { useLayoutEffect, useRef, useState, type ReactNode } from "react";

/** ems is about how wide text is, in the size of its font. */
export function ems(text: string) {
  let n = 0;
  for (const c of text) n += c.codePointAt(0)! >= 0x2e80 ? 1 : 0.58;
  return n;
}

/**
 * columnsFor is how many columns n things take, of the most that fit: the
 * fewest rows, unless that leaves the last one mostly empty.
 */
export function columnsFor(n: number, most: number) {
  let best = 1;
  let least = Infinity;
  for (let c = 1; c <= Math.min(n, most); c++) {
    const rows = Math.ceil(n / c);
    const cost = rows + (rows * c - n) * 0.75;
    if (cost < least) [best, least] = [c, cost];
  }
  return best;
}

/**
 * Fit lays count things in as many columns as its own width has room for,
 * when each needs so many ems and pixels.
 */
export function Fit({ as: Tag = "div", className, count, em, px, least, gap, children }: {
  as?: "div" | "dl"; className: string; count: number; em: number; px: number; least: number; gap: number; children: ReactNode;
}) {
  const at = useRef<HTMLElement>(null);
  const [room, setRoom] = useState<{ width: number; font: number }>();
  useLayoutEffect(() => {
    const el = at.current!;
    const measure = () => {
      const width = el.clientWidth;
      const font = parseFloat(getComputedStyle(el).fontSize) || 14;
      if (width) setRoom(was => was?.width === width && was.font === font ? was : { width, font });
    };
    measure();
    if (typeof ResizeObserver === "undefined") return;
    const size = new ResizeObserver(measure);
    size.observe(el);
    return () => size.disconnect();
  }, []);
  const need = room && Math.max(least, em * room.font + px);
  const columns = need ? columnsFor(count, Math.max(1, Math.floor((room.width + gap) / (need + gap)))) : undefined;
  return <Tag ref={at as never} className={className}
    style={columns ? { gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` } : undefined}>{children}</Tag>;
}
