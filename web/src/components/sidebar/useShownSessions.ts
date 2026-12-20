import { transition } from "@versta/ui";
import { useEffect, useRef, useState } from "react";
import { type SessionRow } from "../../mygo";
import { useView } from "../../hooks";
import type { Collection } from "../../store";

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
  useEffect(() => {
    const next = groupKey(sessions);
    if (next === key.current) {
      setShown(sessions);
      return;
    }
    const first = key.current === "";
    key.current = next;
    if (first) setShown(sessions);
    else transition(() => setShown(sessions));
  }, [sessions]);
  return shown;
}
