import { act } from "../../actions";
import { messages as t } from "../../locales";
import { Button, UndoNote } from "@versta/ui";
import { type InspectorView, Versta } from "../../mygo";

/** 写在代码下面的意见一共有几条，一起发给 Agent。 */
export function ChangesReview({ insp }: { insp: InspectorView }) {
  const count = insp.remarks?.length ?? 0;
  return <>
    {insp.hunkUndone && <div className="undo-spot"><UndoNote label={t.hunkUndone(insp.hunkUndone)} action={t.redo()} onClick={() => act(Versta.redoChange())} /></div>}
    {count > 0 && (
      <div className="pfoot">
        <div className="pfoot-row">
          <span className="grow">{t.remarksCount(count)}</span>
          <Button onClick={() => act(Versta.finishReview(false))}>{t.clearRemarks()}</Button>
          <Button primary onClick={() => act(Versta.finishReview(true))}>{t.sendRemarks()}</Button>
        </div>
      </div>
    )}
  </>;
}
