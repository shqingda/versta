import { useState } from "react";
import { Archive, CircleDot, Code, Copy, Ellipsis, GitBranch, GitFork, Pencil, Pin, Sparkles, Trash2 } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type CurrentView } from "../mygo";
import { usePresence } from "../motion";
import { act } from "../actions";
import { useCan } from "../hooks";
import { useDismiss } from "./Inspector";

/**
 * SessionMenu is the toolbar's ⋯: what can be done to the open session,
 * in four groups (change it, make something of it, put it away), the
 * dangerous last and red. Deleting asks first.
 */
export function SessionMenu({ current, onRename }: { current: CurrentView; onRename: () => void }) {
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const can = useCan();
  const menu = usePresence(open ? true : null);
  const sheet = usePresence(confirm ? current : null);
  useDismiss(open, () => setOpen(false));
  const pick = (f: () => void) => () => {
    setOpen(false);
    f();
  };
  return (
    <>
      <button className={`gcirc lg ${open ? "on" : ""}`} title={t.sessionMenu()} onClick={() => setOpen(!open)} aria-expanded={open}>
        <Ellipsis />
      </button>
      {menu.shown && (
        <div
          className="pop lg m-pop"
          style={{ position: "absolute", right: 14, top: 56, width: 230, transformOrigin: "100% 0" }}
          ref={menu.ref}
          hidden={menu.hidden}
          onPointerDown={(e) => e.stopPropagation()}
        >
          <button className="pi" onClick={pick(onRename)}>
            <Pencil />
            {t.rename()}
          </button>
          {can("retitle") && (
            <button className="pi" onClick={pick(() => act(Versta.retitle(current.id)))}>
              <Sparkles />
              {t.regenerateTitle()}
            </button>
          )}
          <button className="pi" onClick={pick(() => act(Versta.pin(current.id, !current.pinned)))}>
            <Pin />
            {current.pinned ? t.unpin() : t.pin()}
          </button>
          <button className="pi" onClick={pick(() => act(Versta.markUnread(current.id, true)))}>
            <CircleDot />
            {t.markUnread()}
          </button>
          <hr />
          {can("fork") && (
            <button className="pi" onClick={pick(() => act(Versta.fork(current.id)))}>
              <GitFork />
              {t.forkSession()}
            </button>
          )}
          <button className="pi" onClick={pick(() => Versta.sessionMarkdown().then((md) => navigator.clipboard.writeText(md)))}>
            <Copy />
            {t.exportMarkdown()}
          </button>
          {current.editor && (
            <button className="pi" onClick={pick(() => act(Versta.openInEditor()))}>
              <Code />
              {current.editor}
            </button>
          )}
          {current.handoff && (
            <>
              <hr />
              <button className="pi" onClick={pick(() => act(Versta.setWorktree(current.handoff === t.handoffToWorktree())))}>
                <GitBranch />
                {current.handoff}
              </button>
            </>
          )}
          <hr />
          <button className="pi" onClick={pick(() => act(Versta.archive(current.id, !current.archived)))}>
            <Archive />
            {current.archived ? t.unarchive() : t.archive()}
          </button>
          <button className="pi danger" onClick={pick(() => setConfirm(true))}>
            <Trash2 />
            {t.deleteSession()}
          </button>
        </div>
      )}
      {sheet.shown && (
        <>
          <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={() => setConfirm(false)} />
          <div className="sheet lg m-sheet" ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" aria-label={t.deleteTitle(sheet.shown.title)}>
            <h3>{t.deleteTitle(sheet.shown.title)}</h3>
            <p>{t.deleteBody()}</p>
            <div className="sbtns">
              <button className="cbtn" autoFocus onClick={() => setConfirm(false)}>
                {t.cancel()}
              </button>
              <button
                className="cbtn danger"
                onClick={() => {
                  setConfirm(false);
                  act(Versta.delete(sheet.shown!.id));
                }}
              >
                {t.delete()}
              </button>
            </div>
          </div>
        </>
      )}
    </>
  );
}
