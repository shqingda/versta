import { transition } from "@versta/ui";
import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { type SessionRow } from "../../mygo";
import { useView } from "../../hooks";
import type { Collection } from "../../store";
import { rowsMoved, rowTops } from "./settling";

/** groupKey is what moves rows around the sidebar: their order and groups. */
const groupKey = (c: Collection<SessionRow> | undefined) =>
  c ? c.order.map((id) => id + ":" + c.byId[id]?.group).join(",") : "";

/**
 * useShownSessions follows the view's sessions, moving rows to new places
 * in a view transition when a session changes group or order. Other changes
 * (titles, times) apply as they come.
 */
export function useShownSessions() {
  const sessions = useView((s) => s.sessions);
  const [shown, setShown] = useState(sessions);
  const key = useRef(groupKey(sessions));
  const before = useRef<{ tops: Map<string, number>; finished: Promise<void> }>(undefined);
  const latest = useRef(sessions);
  const pending = useRef<symbol>(undefined);
  useEffect(() => {
    latest.current = sessions;
    const next = groupKey(sessions);
    if (next === key.current) {
      if (!pending.current) setShown(sessions);
      return;
    }
    const first = key.current === "";
    key.current = next;
    const token = pending.current = Symbol();
    const commit = (finished?: Promise<void>) => {
      if (pending.current !== token) return;
      pending.current = undefined;
      if (finished) before.current = { tops: rowTops(), finished };
      setShown(latest.current);
    };
    if (first) commit();
    else transition(commit);
  }, [sessions]);
  useLayoutEffect(() => {
    if (before.current) rowsMoved(before.current.tops, rowTops(), before.current.finished);
    before.current = undefined;
  }, [shown]);
  return shown;
}
