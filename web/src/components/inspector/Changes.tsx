import { Check, ChevronsDownUp, ChevronsUpDown, ChevronsUpDown as Expand, X } from "lucide-react";
import { useCallback, useContext, useEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { usePresence } from "../../motion";
import { Versta } from "../../mygo";
import { FormBones } from "../Bones";
import { Button, Field, IconButton, Menu, MenuItem, UndoNote } from "../UI";
import { ChangedFile } from "./ChangedFile";
import { CommitFooter } from "./CommitFooter";
import { Discard } from "./Discard";
import { useNear } from "./useNear";

/** 接近列表末尾时，每次多画这么多个文件。 */
const batch = 60;

/** 改动页：选择对比范围、逐个文件审查、给行写意见，底部是提交。 */
export function Changes() {
  const insp = useContext(PanelContent)?.inspector;
  const changes = useContext(PanelContent)?.changes;
  const [fold, setFold] = useState({ all: false, rev: 0 });
  const [split, setSplit] = useState(false);
  const [discard, setDiscard] = useState({ path: "", open: false });
  const ask = useCallback((path: string) => setDiscard({ path, open: true }), []);
  const [drawn, setDrawn] = useState(batch);
  const [scopeMenu, setScopeMenu] = useState(false);
  const menu = usePresence(scopeMenu ? true : null);
  useDismiss(scopeMenu, () => setScopeMenu(false));
  if (!insp) return null;
  const files = changes ? changes.order.map((id) => changes.byId[id]!).filter(Boolean) : [];
  const scopes = [
    { id: "turn", name: t.thisTurn() },
    { id: "session", name: t.scopeSession() },
    { id: "uncommitted", name: t.scopeUncommitted() },
    { id: "base", name: insp.base ? t.againstBase(insp.base) : t.againstBranch() },
  ];
  return (
    <>
      <Discard open={discard.open} path={discard.path} onClose={() => setDiscard({ ...discard, open: false })} />
      {(insp.ahead || insp.prLabel) && (
        <div className="scope l2">
          <span className="ell">{insp.branch}</span>
          <span className="grow ell" title={insp.ahead}>{insp.ahead}</span>
          {insp.prLabel && <button className="popup" disabled={!insp.prLink} onClick={() => act(Versta.openLink(insp.prLink!))}>{insp.prLabel}</button>}
        </div>
      )}
      <div className="scope">
        <button className={`popup ${scopeMenu ? "open" : ""}`} onClick={() => setScopeMenu(!scopeMenu)} aria-expanded={scopeMenu}>
          {scopes.find((s) => s.id === insp.scope)?.name}
          <ChevronsUpDown className="ud" />
        </button>
        {menu.shown && (
          <Menu motion className="menu" style={{ top: 34, left: 10, transformOrigin: "0 0" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
            {scopes.map((s) => (
              <MenuItem
                key={s.id}

                onClick={() => {
                  setScopeMenu(false);
                  act(Versta.showInspector(true, s.id));
                }}
              >
                <span className="ck">{s.id === insp.scope && <Check />}</span>
                {s.name}
              </MenuItem>
            ))}
          </Menu>
        )}
        <span className="l2" style={{ fontSize: 12 }}>
          {insp.loading ? <span className="spin" /> : t.filesCount(insp.files)}
        </span>
        <span className="grow" />
        <IconButton title={fold.all ? t.expandAll() : t.collapseAll()} onClick={() => setFold({ all: !fold.all, rev: fold.rev + 1 })}>
          {fold.all ? <Expand /> : <ChevronsDownUp />}
        </IconButton>
        <span className="seg plain">
          <button className={split ? "" : "on"} onClick={() => setSplit(false)}>
            {t.diffUnified()}
          </button>
          <button className={split ? "on" : ""} onClick={() => setSplit(true)}>
            {t.diffSplit()}
          </button>
        </span>
      </div>
      <div className="files">
        {insp.revision && <details className="revision-check" key={insp.revision}>
          <summary>{t.checkRevision()} · <span className="mono">{insp.revision.slice(0, 8)}</span>
            {insp.testing ? <span className="spin" /> : insp.result && <span className={insp.result.passed ? "l2" : "danger"}> · {insp.result.passed ? t.checksPass() : t.checksFail()}</span>}
          </summary>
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
        </details>}
        {insp.error && <div className="notice bad">{insp.error}</div>}
        {insp.loading && files.length === 0 && <FormBones />}
        {!insp.loading && files.length === 0 && (
          <div className="sbempty">{insp.scope === "uncommitted" ? t.noUncommitted() : t.noChangesYet()}</div>
        )}
        {files.slice(0, drawn).map((f) => (
          <ChangedFile key={f.id + ":" + fold.rev} collapsed={fold.all} file={f} split={split} scope={insp.scope} read={insp.read} onDiscard={ask} />
        ))}
        {drawn < files.length && <More key={drawn} onNear={() => setDrawn(drawn + batch)} />}
      </div>
      {insp.hunkUndone && <div className="undo-spot"><UndoNote label={t.hunkUndone(insp.hunkUndone)} action={t.redo()} onClick={() => act(Versta.redoChange())} /></div>}
      {!!insp.remarks?.length && (
        <div className="pfoot">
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
      {insp.scope !== "base" && <CommitFooter />}
    </>
  );
}

function More({ onNear }: { onNear: () => void }) {
  const end = useRef<HTMLDivElement>(null);
  const near = useNear(end);
  useEffect(() => { if (near) onNear(); }, [near]); // eslint-disable-line react-hooks/exhaustive-deps
  return <div ref={end} style={{ height: 1 }} />;
}
