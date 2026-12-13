import { act } from "../../actions";
import { messages as t } from "../../locales";
import { usePresence } from "../../motion";
import { Versta } from "../../mygo";
import { Button, Sheet } from "../UI";

/** 丢弃未提交改动前的确认。path 为空表示全部文件。 */
export function Discard({ open, path, onClose }: { open: boolean; path: string; onClose: () => void }) {
  const sheet = usePresence(open ? true : null);
  if (!sheet.shown) return null;
  const title = path ? t.discardFileTitle(path.split("/").pop() ?? path) : t.discardAllTitle();
  return (
    <Sheet ref={sheet.ref} hidden={sheet.hidden} onDismiss={onClose} role="alertdialog" aria-label={title}>
      <h3>{title}</h3>
      <p>{t.discardBody()}</p>
      <div className="sbtns">
        <Button autoFocus onClick={onClose}>
          {t.cancel()}
        </Button>
        <Button
          danger
          onClick={() => {
            onClose();
            act(Versta.discard(path));
          }}
        >
          {t.discardIt()}
        </Button>
      </div>
    </Sheet>
  );
}
