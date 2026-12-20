import { X } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { Button, Field, IconButton } from "@versta/ui";
import { Versta } from "../../mygo";
import type { InspectorView } from "../../mygo";

export function RevisionActions({ insp, close }: { insp: InspectorView; close: () => void }) {
  return (
    <div className="revision-check" key={insp.revision}>
      <div className="rev-head">
        <span className="ell grow">
          {t.checkRevision()} · <span className="mono">{insp.revision!.slice(0, 8)}</span>
          {insp.testing ? <span className="spin" /> : insp.result && <span className={insp.result.passed ? "l2" : "danger"}> · {insp.result.passed ? t.checksPass() : t.checksFail()}</span>}
        </span>
        <IconButton title={t.close()} onClick={close}><X /></IconButton>
      </div>
      <form onSubmit={e => {
        e.preventDefault();
        act(Versta.testRevision(insp.revision!, String(new FormData(e.currentTarget).get("command"))));
      }}>
        <Field small required className="grow mono" aria-label={t.checkRevision()} name="command" defaultValue={insp.testCommand} disabled={insp.testing} />
        <Button small disabled={insp.testing || insp.committing}>{t.runNow()}</Button>
      </form>
      {insp.result && <pre className="mono sel">{insp.result.command}{"\n"}{insp.result.output}</pre>}
      {insp.prTitle && <div className="btns">
        <span className="grow ell" title={insp.prTitle}>{insp.prTitle}</span>
        <Button small disabled={insp.pushing || insp.committing} onClick={() => act(Versta.publishChecked(insp.revision!))}>{t.publishChecked()}</Button>
      </div>}
    </div>
  );
}
