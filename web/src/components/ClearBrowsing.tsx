import { act } from "../actions";
import { messages as t } from "../locales";
import { usePresence } from "../motion";
import { Versta } from "../mygo";
import { Button, Sheet } from "./UI";

/** ClearBrowsing asks before what sites stored in the browser is deleted. */
export function ClearBrowsing({ open, onClose, onDone }: { open: boolean; onClose: () => void; onDone?: () => void }) {
  const sheet = usePresence(open ? true : null);
  if (!sheet.shown) return null;
  return (
    <>
      <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={onClose} />
      <Sheet ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" aria-label={t.clearBrowserData()} onKeyDown={(e) => { if (e.key === "Escape") { e.stopPropagation(); onClose(); } }}>
        <h3>{t.clearBrowserData()}</h3>
        <p>{t.clearWebBody()}</p>
        <div className="sbtns">
          <Button autoFocus onClick={onClose}>{t.cancel()}</Button>
          <Button danger onClick={() => { onClose(); act(Versta.clearBrowsing().then(onDone)); }}>{t.clearWebOK()}</Button>
        </div>
      </Sheet>
    </>
  );
}
