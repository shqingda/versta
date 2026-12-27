import { type RefObject, useEffect, useLayoutEffect, useRef, useState } from "react";
import { settled } from "./motion";

/** useLeaving keeps tabs that were closed where they were until they have shrunk away. */
export function useLeaving<T extends { id: string | number }>(tabs: T[], strip: RefObject<HTMLElement | null>, keepLast = false) {
  const [, redraw] = useState(0);
  const rows = tabs.map((row) => ({ row, leaving: false }));
  const last = useRef(rows);
  const ids = new Set(tabs.map((x) => x.id));
  last.current.forEach((x, i) => {
    if (!ids.has(x.row.id) && (keepLast || tabs.length > 0)) rows.splice(Math.min(i, rows.length), 0, { row: x.row, leaving: true });
  });
  const gone = JSON.stringify(rows.filter((x) => x.leaving).map((x) => x.row.id));
  useLayoutEffect(() => { last.current = rows; });
  useEffect(() => {
    if (gone === "[]" || !strip.current) return;
    let live = true;
    void settled(strip.current!).then(() => {
      if (!live) return;
      last.current = last.current.filter((x) => !x.leaving);
      redraw((n) => n + 1);
    });
    return () => { live = false; };
  }, [gone]); // eslint-disable-line react-hooks/exhaustive-deps
  return rows;
}
