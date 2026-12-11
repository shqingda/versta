import { useEffect, useState } from "react";
import { ChevronDown, ChevronsUpDown, Check, RotateCcw, RotateCw } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type ChangedFile, type FileDiff, type DiffLine } from "../mygo";
import { useView } from "../hooks";
import { usePresence } from "../motion";
import { act } from "../actions";

/**
 * Inspector is the panel beside the session: the changes of the session's
 * turns, or what the folder has not committed, file by file. It slides in
 * from the right edge. Go reads the files and their diffs; the page only
 * picks how a diff is laid out.
 */
export function Inspector() {
  const insp = useView((s) => s.inspector);
  const panel = usePresence(insp);
  if (!panel.shown) return null;
  return (
    <aside className="insp m-side" ref={panel.ref} hidden={panel.hidden}>
      <Body />
    </aside>
  );
}

function Body() {
  const insp = useView((s) => s.inspector);
  const changes = useView((s) => s.changes);
  const [split, setSplit] = useState(false);
  const [scopeMenu, setScopeMenu] = useState(false);
  const menu = usePresence(scopeMenu ? true : null);
  useDismiss(scopeMenu, () => setScopeMenu(false));
  if (!insp) return null;
  const files = changes ? changes.order.map((id) => changes.byId[id]!).filter(Boolean) : [];
  const scopes = [
    { id: "session", name: t.scopeSession() },
    { id: "uncommitted", name: t.scopeUncommitted() },
  ];
  return (
    <>
      <div className="itb">
        <span className="seg lg">
          <span className="on">{t.changes()}</span>
        </span>
      </div>
      <div className="scope">
        <button className={`popup ${scopeMenu ? "open" : ""}`} onClick={() => setScopeMenu(!scopeMenu)} aria-expanded={scopeMenu}>
          {scopes.find((s) => s.id === insp.scope)?.name}
          <ChevronsUpDown className="ud" />
        </button>
        {menu.shown && (
          <div className="pop lg menu m-pop" style={{ top: 34, left: 10, transformOrigin: "0 0" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
            {scopes.map((s) => (
              <button
                key={s.id}
                className="pi"
                onClick={() => {
                  setScopeMenu(false);
                  act(Versta.showInspector(true, s.id));
                }}
              >
                <span className="ck">{s.id === insp.scope && <Check />}</span>
                {s.name}
              </button>
            ))}
          </div>
        )}
        <span className="l2" style={{ fontSize: 12 }}>
          {insp.loading ? <span className="spin" /> : t.filesCount(insp.files)}
        </span>
        <span className="grow" />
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
        {insp.error && <div className="notice bad">{insp.error}</div>}
        {!insp.loading && files.length === 0 && (
          <div className="sbempty">{insp.scope === "uncommitted" ? t.noUncommitted() : t.noChangesYet()}</div>
        )}
        {files.map((f) => (
          <File key={f.id} file={f} split={split} scope={insp.scope} />
        ))}
      </div>
      <Footer />
    </>
  );
}

function File({ file, split, scope }: { file: ChangedFile; split: boolean; scope: string }) {
  const [open, setOpen] = useState(true);
  return (
    <div className={`fileblk ${file.reverted ? "reverted" : ""}`}>
      <div className="fh">
        <button className={`disc ${open ? "" : "shut"}`} style={{ margin: 0 }} onClick={() => setOpen(!open)} aria-expanded={open}>
          <ChevronDown />
        </button>
        <span className="mono grow ell" title={file.abs}>
          {file.path}
        </span>
        <span className="add">+{file.added}</span>
        <span className="del">−{file.removed}</span>
        {scope === "session" && file.turnSeq ? (
          <button
            className="ib"
            title={file.reverted ? t.redoFile() : t.revertFile()}
            onClick={() => act(Versta.revertFile(file.turnSeq!, file.abs, !!file.reverted))}
          >
            {file.reverted ? <RotateCw /> : <RotateCcw />}
          </button>
        ) : null}
      </div>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>{file.diff ? split ? <SplitDiff diff={file.diff} /> : <Unified diff={file.diff} /> : <div className="dl l3"><span className="spin" /></div>}</div>
      </div>
    </div>
  );
}

function Unified({ diff }: { diff: FileDiff }) {
  return (
    <div className="idiff">
      {diff.hunks.map((h, i) => (
        <div key={i}>
          <div className="dl hh">{h.header}</div>
          {h.lines.map((l, j) => (
            <Line key={j} l={l} />
          ))}
        </div>
      ))}
    </div>
  );
}

function Line({ l }: { l: DiffLine }) {
  const cls = l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : "";
  const mark = l.kind === "add" ? "+" : l.kind === "del" ? "-" : " ";
  return (
    <div className={`dl ${cls}`}>
      <span className="n">{l.kind === "add" ? l.new : l.old}</span>
      <span className={l.kind === "add" ? "add" : l.kind === "del" ? "del" : "l3"}>{mark}</span>
      {l.text}
    </div>
  );
}

/** SplitDiff lays a hunk out old beside new: removed lines face the lines added in their place. */
function SplitDiff({ diff }: { diff: FileDiff }) {
  return (
    <div className="idiff split">
      {diff.hunks.map((h, i) => {
        const rows: [DiffLine | null, DiffLine | null][] = [];
        let dels: DiffLine[] = [];
        let adds: DiffLine[] = [];
        const pair = () => {
          for (let k = 0; k < Math.max(dels.length, adds.length); k++) rows.push([dels[k] ?? null, adds[k] ?? null]);
          dels = [];
          adds = [];
        };
        for (const l of h.lines) {
          if (l.kind === "del") dels.push(l);
          else if (l.kind === "add") adds.push(l);
          else {
            pair();
            rows.push([l, l]);
          }
        }
        pair();
        return (
          <div key={i}>
            <div className="dl hh">{h.header}</div>
            {rows.map(([a, b], j) => (
              <div key={j} className="srow">
                <Half l={a} side="old" />
                <Half l={b} side="new" />
              </div>
            ))}
          </div>
        );
      })}
    </div>
  );
}

function Half({ l, side }: { l: DiffLine | null; side: "old" | "new" }) {
  if (!l) return <div className="dl empty" />;
  const cls = l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : "";
  return (
    <div className={`dl ${cls}`}>
      <span className="n">{side === "old" ? l.old : l.new}</span>
      {l.text}
    </div>
  );
}

function Footer() {
  const insp = useView((s) => s.inspector);
  const [message, setMessage] = useState("");
  const [more, setMore] = useState(false);
  const menu = usePresence(more ? true : null);
  useDismiss(more, () => setMore(false));
  if (!insp) return null;
  if (insp.scope === "session") {
    return (
      <div className="pfoot">
        <div className="btns">
          <button className="cbtn sm" disabled={!insp.canRevert} onClick={() => act(Versta.revertAll())}>
            {t.undoAll()}
          </button>
          <span className="grow" />
        </div>
      </div>
    );
  }
  const commit = (push: boolean) => {
    setMore(false);
    act(Versta.commit(message, push).then(() => setMessage("")));
  };
  return (
    <div className="pfoot">
      <textarea className="msg" placeholder={t.commitMessage()} value={message} onChange={(e) => setMessage(e.target.value)} />
      <div className="btns">
        {insp.branch && <span className="l2 ell" style={{ fontSize: 12 }}>{insp.branch}</span>}
        <span className="grow" />
        {insp.canPush && (
          <button className="cbtn sm" disabled={insp.pushing} onClick={() => act(Versta.push())}>
            {insp.pushing ? <span className="spin" /> : t.push()}
          </button>
        )}
        <span className="split">
          <button disabled={!insp.canCommit || insp.committing || !message.trim()} onClick={() => commit(false)}>
            {insp.committing ? <span className="spin" /> : t.commit()}
          </button>
          <button disabled={!insp.canCommit || insp.committing} onClick={() => setMore(!more)} aria-expanded={more}>
            <ChevronDown />
          </button>
        </span>
        {menu.shown && (
          <div className="pop lg menu m-pop" style={{ right: 12, bottom: 50, transformOrigin: "100% 100%" }} ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
            <button className="pi" disabled={!message.trim()} onClick={() => commit(true)}>
              {t.commitAndPush()}
            </button>
          </div>
        )}
      </div>
    </div>
  );
}

/** useDismiss shuts a menu on a press elsewhere or esc. */
export function useDismiss(open: boolean, close: () => void) {
  useEffect(() => {
    if (!open) return;
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        close();
      }
    };
    window.addEventListener("pointerdown", close);
    window.addEventListener("keydown", key, true);
    return () => {
      window.removeEventListener("pointerdown", close);
      window.removeEventListener("keydown", key, true);
    };
  }, [open]); // eslint-disable-line react-hooks/exhaustive-deps
}
