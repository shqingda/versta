import { useEffect } from "react";
import { createPortal } from "react-dom";
import { act } from "../actions";
import { messages as t } from "../locales";
import { usePresence } from "../motion";
import { type SessionRow, Versta } from "../mygo";
import { Button, Sheet } from "./UI";

type Target = Pick<SessionRow, "id" | "title" | "state" | "archived" | "worktree">;

/** DeleteSession asks before a session is deleted for good, and says what goes and what stays. */
export function DeleteSession({ session, onClose }: { session: Target | null; onClose: () => void }) {
  const sheet = usePresence(session);
  useEffect(() => {
    if (!session) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      e.stopPropagation();
      e.preventDefault();
      onClose();
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [session]); // eslint-disable-line react-hooks/exhaustive-deps
  const x = sheet.shown;
  if (!x) return null;
  return createPortal(
    <>
      <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={onClose} />
      <Sheet ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" aria-label={t.deleteTitle(x.title)}>
        <h3>{t.deleteTitle(x.title)}</h3>
        {x.state !== "idle" && <p>{t.deleteStops()}</p>}
        <p>{x.archived ? t.deleteArchivedBody() : t.deleteBody()}</p>
        {x.worktree && <p className="sel">{t.deleteKeepsWork(x.worktree)}</p>}
        <div className="sbtns">
          <Button autoFocus onClick={onClose}>{t.cancel()}</Button>
          <Button danger onClick={() => { onClose(); act(Versta.delete(x.id)); }}>{t.delete()}</Button>
        </div>
      </Sheet>
    </>,
    document.body,
  );
}
