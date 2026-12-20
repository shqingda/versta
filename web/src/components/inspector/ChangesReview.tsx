import { X } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { Button, IconButton, UndoNote } from "@versta/ui";
import { Versta } from "../../mygo";
import type { InspectorView } from "../../mygo";

export function ChangesReview({ insp }: { insp: InspectorView }) {
  return <>
    {insp.hunkUndone && <div className="undo-spot"><UndoNote label={t.hunkUndone(insp.hunkUndone)} action={t.redo()} onClick={() => act(Versta.redoChange())} /></div>}
    {!!insp.remarks?.length && (
      <div className="pfoot remarks">
        {insp.remarks.map(r => (
          <div key={r.file + r.side + r.line} className="fh">
            <span className="ell grow" title={r.text}>{r.path}:{r.line} · {r.text}</span>
            <IconButton title={t.removeRemark()} onClick={() => act(Versta.reviewLine(r.file, r.side, r.line, ""))}><X /></IconButton>
          </div>
        ))}
        <div className="btns">
          <Button small onClick={() => act(Versta.finishReview(false))}>{t.clearRemarks()}</Button>
          <Button small primary onClick={() => act(Versta.finishReview(true))}>{t.sendRemarks()}</Button>
        </div>
      </div>
    )}
  </>;
}
