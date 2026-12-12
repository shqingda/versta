import { ToolButton, ToolGroup } from "./Tools";
import { useEffect, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { Archive, CircleDot, Code, Copy, Ellipsis, GitBranch, GitFork, Pencil, Pin, Sparkles, Trash2 } from "lucide-react";
import { messages as t } from "../locales";
import { Versta, type CurrentView } from "../mygo";
import { usePresence } from "../motion";
import { act } from "../actions";
import { useCan, useDismiss } from "../hooks";

/**
 * SessionMenu is the toolbar's ⋯: what can be done to the open session,
 * in four groups (change it, make something of it, put it away), the
 * dangerous last and red. Deleting asks first. children are the buttons
 * before it in the same capsule; the menu is outside, as glass in glass
 * does not blur.
 */
export function SessionMenu({ current, onRename, children }: { current: CurrentView; onRename: () => void; children?: ReactNode }) {
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState<CurrentView | null>(null);
  const can = useCan();
  const menu = usePresence(open ? true : null);
  const sheet = usePresence(confirm);
  useDismiss(open, () => setOpen(false));
  useEffect(() => {
    setConfirm(null);
    setOpen(false);
  }, [current.id]);
  useEffect(() => {
    if (!confirm) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        e.stopPropagation();
        e.preventDefault();
        setConfirm(null);
      }
    };
    window.addEventListener("keydown", onKey, true);
    return () => window.removeEventListener("keydown", onKey, true);
  }, [confirm]);
  const pick = (f: () => void) => () => {
    setOpen(false);
    f();
  };
  return (
    <>
      <ToolGroup>
        {children}
        <ToolButton
          className={open ? "on" : ""}
          title={t.sessionMenu()}
          onPointerDown={(e) => e.stopPropagation()}
          onClick={() => setOpen(!open)}
          aria-expanded={open}
        >
          <Ellipsis />
        </ToolButton>
      </ToolGroup>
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
          <button className="pi danger" onClick={pick(() => setConfirm(current))}>
            <Trash2 />
            {t.deleteSession()}
          </button>
        </div>
      )}
      {sheet.shown &&
        createPortal(
          <>
            <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={() => setConfirm(null)} />
            <div className="sheet lg m-sheet" ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" aria-label={t.deleteTitle(sheet.shown.title)}>
              <h3>{t.deleteTitle(sheet.shown.title)}</h3>
              <p>{t.deleteBody()}</p>
              {sheet.shown.worktree && <p className="sel">{t.deleteKeepsWork(sheet.shown.worktree)}</p>}
              <div className="sbtns">
                <button className="cbtn" autoFocus onClick={() => setConfirm(null)}>
                  {t.cancel()}
                </button>
                <button
                  className="cbtn danger"
                  onClick={() => {
                    const targetId = sheet.shown!.id;
                    setConfirm(null);
                    act(Versta.delete(targetId));
                  }}
                >
                  {t.delete()}
                </button>
              </div>
            </div>
          </>,
          document.body,
        )}
    </>
  );
}
