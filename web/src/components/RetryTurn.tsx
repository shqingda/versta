import { SheetPresence, Button, IconButton, Sheet } from "@versta/ui";
import { RotateCcw } from "lucide-react";
import { useState } from "react";
import { act } from "../actions";
import { getState } from "../store";
import { useView } from "../hooks";
import { messages as t } from "../locales";
import { Versta } from "../mygo";
import { bi } from "../prefs";

export function RetryTurn({ seq, icon }: { seq?: number; icon?: boolean }) {
  const [target, setTarget] = useState<string>();
  if (!seq || seq < 1) return null;
  const ask = () => setTarget(getState()?.current?.id);
  const close = () => setTarget(undefined);
  const title = bi("回退并重试", "Rewind and retry");
  return <>
    {icon ? <IconButton title={title} aria-label={title} onClick={ask}><RotateCcw /></IconButton>
      : <Button small onClick={ask}><RotateCcw size={12} /> {t.retry()}</Button>}
    <SheetPresence>{target && <Confirmation session={target} seq={seq} close={close} title={title} />}</SheetPresence>
  </>;
}

function Confirmation({ session, seq, close, title }: { session: string; seq: number; close: () => void; title: string }) {
  const current = useView(s => s.current?.id);
  const busy = useView(s => !!s.composer?.busy);
  if (current !== session) return null;
  return <Sheet onDismiss={close} role="alertdialog" aria-label={title}>
        <h3>{title}</h3>
        <p>{bi("将回退到这轮对话之前，再次发送原提问。这一轮及后续的文件改动也可能被撤销。", "This rewinds the conversation and resends the original prompt. File changes from this turn and later turns may also be undone.")}</p>
        <div className="sbtns">
          <Button autoFocus onClick={close}>{t.cancel()}</Button>
          <Button danger disabled={busy} onClick={() => { close(); act(Versta.retryTurn(session, seq)); }}>{title}</Button>
        </div>
  </Sheet>;
}
