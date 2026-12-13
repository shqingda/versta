import { useControl } from "../hooks";
import { Button, Menu, MenuItem, Sheet } from "./UI";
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
  useControl("delete", () => setConfirm(current));
  const review = current.worktrees;
  const work = (action: string, target = "") => act(Versta.worktreeAction(action, target));
  useDismiss(!!review, () => work("close"));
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
        <Menu
          motion
          style={{ position: "absolute", right: 14, top: 56, width: 230, transformOrigin: "100% 0" }}
          ref={menu.ref}
          hidden={menu.hidden}
          onPointerDown={(e) => e.stopPropagation()}
        >
          <MenuItem onClick={pick(onRename)}>
            <Pencil />
            {t.rename()}
          </MenuItem>
          {can("retitle") && (
            <MenuItem onClick={pick(() => act(Versta.retitle(current.id)))}>
              <Sparkles />
              {t.regenerateTitle()}
            </MenuItem>
          )}
          <MenuItem onClick={pick(() => act(Versta.pin(current.id, !current.pinned)))}>
            <Pin />
            {current.pinned ? t.unpin() : t.pin()}
          </MenuItem>
          <MenuItem onClick={pick(() => act(Versta.markUnread(current.id, true)))}>
            <CircleDot />
            {t.markUnread()}
          </MenuItem>
          <hr />
          {can("fork") && (
            <MenuItem onClick={pick(() => act(Versta.fork(current.id)))}>
              <GitFork />
              {t.forkSession()}
            </MenuItem>
          )}
          <MenuItem onClick={pick(() => Versta.sessionMarkdown().then((md) => navigator.clipboard.writeText(md)))}>
            <Copy />
            {t.exportMarkdown()}
          </MenuItem>
          {current.editor && (
            <MenuItem onClick={pick(() => act(Versta.openInEditor()))}>
              <Code />
              {current.editor}
            </MenuItem>
          )}
          {current.handoff && (
            <>
              <hr />
              <MenuItem onClick={pick(() => current.worktree ? work("preview") : act(Versta.setWorktree(true)))}>
                <GitBranch />
                {current.worktree ? t.wtChanges() : current.handoff}
              </MenuItem>
              {!current.worktree && <MenuItem onClick={pick(() => work("preview"))}>
                <GitBranch />{t.wtManage()}
              </MenuItem>}
            </>
          )}
          <hr />
          <MenuItem onClick={pick(() => act(Versta.archive(current.id, !current.archived)))}>
            <Archive />
            {current.archived ? t.unarchive() : t.archive()}
          </MenuItem>
          <MenuItem danger onClick={pick(() => setConfirm(current))}>
            <Trash2 />
            {t.deleteSession()}
          </MenuItem>
        </Menu>
      )}
      {review && createPortal(<>
        <div className="scrim" />
        <Sheet wide className="work-review" role="dialog" aria-label={t.worktree()} onPointerDown={e => e.stopPropagation()}>
          {review.branch && <>
            <h3>{t.wtChanges()}</h3>
            <p className="sel">{review.branch} → {review.local}</p>
            {review.diff && <pre className="sel">{review.diff}</pre>}
            {review.merging ? <>
              <p>{review.conflicts?.length ? t.wtConflicts() : t.wtReady()}</p>
              {review.conflicts?.map(path => <div key={path} className="work-row">
                <span className="sel">{path}</span>
                <Button small onClick={() => work("session", path)}>{t.wtOurs()}</Button>
                <Button small onClick={() => work("local", path)}>{t.wtLocal()}</Button>
              </div>)}
            </> : review.diverged && <p>{t.wtDiverged()}</p>}
          </>}
          {(!review.branch || review.leftovers?.length) && <>
            <h3>{t.wtOld()}</h3>
            {!review.leftovers?.length && <p>{t.wtEmpty()}</p>}
            {review.leftovers?.map(row => <div key={row.branch} className="work-row">
              <span className="sel">{row.branch}{row.path && <p>{row.path}</p>}</span>
              {row.safe ? <Button small onClick={() => work("clean", row.branch)}>{t.wtClean()}</Button> : <p>{t.wtBlocked()}</p>}
            </div>)}
          </>}
          <div className="sbtns">
            <Button onClick={() => work("close")}>{t.close()}</Button>
            {review.merging ? <>
              <Button danger onClick={() => work("abort")}>{t.wtAbort()}</Button>
              {!review.conflicts?.length && <Button primary onClick={() => work("finish")}>{t.wtCommit()}</Button>}
            </> : review.diverged ? <Button primary onClick={() => work("merge")}>{t.wtStart()}</Button>
              : review.branch && <Button primary onClick={() => act(Versta.setWorktree(false))}>{t.handoffToLocal()}</Button>}
          </div>
        </Sheet>
      </>, document.body)}
      {sheet.shown &&
        createPortal(
          <>
            <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={() => setConfirm(null)} />
            <Sheet ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" aria-label={t.deleteTitle(sheet.shown.title)}>
              <h3>{t.deleteTitle(sheet.shown.title)}</h3>
              <p>{t.deleteBody()}</p>
              {sheet.shown.worktree && <p className="sel">{t.deleteKeepsWork(sheet.shown.worktree)}</p>}
              <div className="sbtns">
                <Button autoFocus onClick={() => setConfirm(null)}>
                  {t.cancel()}
                </Button>
                <Button
                  danger
                  onClick={() => {
                    const targetId = sheet.shown!.id;
                    setConfirm(null);
                    act(Versta.delete(targetId));
                  }}
                >
                  {t.delete()}
                </Button>
              </div>
            </Sheet>
          </>,
          document.body,
        )}
    </>
  );
}
