import { X } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { Button, Field, IconButton } from "@versta/ui";
import { Versta } from "../../mygo";
import type { InspectorView } from "../../mygo";

export function RevisionActions({ insp, close }: { insp: InspectorView; close: () => void }) {
  const head = insp.revision;
  const target = head && `${t.checkRevision()} ${head.slice(0, 8)}`;
  const failed = insp.result && !insp.result.passed && !insp.result.unconfirmed && !insp.testStale;
  return (
    <div className="revision-check" key={insp.revision}>
      <div className="rev-head">
        <span className="ell grow" role="status" title={insp.testSummary || target}>
          {insp.testSummary ? <span className={failed ? "danger" : "l2"}>{insp.testSummary}</span> : target}
          {insp.testing && <span className="spin" />}
        </span>
        <IconButton title={t.close()} onClick={close}><X /></IconButton>
      </div>
      {head && <form onSubmit={e => {
        e.preventDefault();
        act(Versta.testRevision(head, String(new FormData(e.currentTarget).get("command"))));
      }}>
        <Field small required className="grow mono" aria-label={t.checkRevision()} name="command" defaultValue={insp.testCommand} disabled={insp.testing} />
        <Button small title={target} disabled={insp.testing || insp.committing}>{t.runNow()}{insp.testStale && <> <span className="mono">{head.slice(0, 8)}</span></>}</Button>
      </form>}
      {insp.result && <pre className="mono sel">{insp.result.command}{"\n"}{insp.result.output}</pre>}
      {head && insp.prTitle && <div className="btns">
        <span className="grow ell" title={insp.prTitle}>{insp.prTitle}</span>
        <Button small disabled={insp.pushing || insp.committing} onClick={() => act(Versta.publishChecked(head))}>{t.publishChecked()}</Button>
      </div>}
    </div>
  );
}
