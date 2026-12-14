import { act } from "../actions";
import { messages as t } from "../locales";
import { Button, Sheet, usePresence } from "@versta/ui";
import { type ProjectRemovalInfo, type SessionRow, Versta } from "../mygo";
import { bi } from "../prefs";

type Target = Pick<SessionRow, "id" | "title" | "state" | "archived" | "worktree">;

/** DeleteSession asks before a session is deleted for good, and says what goes and what stays. */
export function DeleteSession({ session, onClose }: { session: Target | null; onClose: () => void }) {
  const sheet = usePresence(session);
  const x = sheet.shown;
  if (!x) return null;
  return (
    <Sheet ref={sheet.ref} hidden={sheet.hidden} onDismiss={onClose} role="alertdialog" aria-label={t.deleteTitle(x.title)}>
      <h3>{t.deleteTitle(x.title)}</h3>
      {x.state !== "idle" && <p>{t.deleteStops()}</p>}
      <p>{x.archived ? t.deleteArchivedBody() : t.deleteBody()}</p>
      {x.worktree && <p className="sel">{t.deleteKeepsWork(x.worktree)}</p>}
      <div className="sbtns">
        <Button autoFocus onClick={onClose}>{t.cancel()}</Button>
        <Button danger onClick={() => { onClose(); act(Versta.delete(x.id)); }}>{t.delete()}</Button>
      </div>
    </Sheet>
  );
}

/** RemoveProject asks whether to hide the project or delete its Versta data, coordinating busy terminals and preserving code files. */
export function RemoveProject({ info, onClose }: { info: ProjectRemovalInfo | null; onClose: () => void }) {
  const sheet = usePresence(info);
  const x = sheet.shown;
  if (!x) return null;
  return (
    <Sheet ref={sheet.ref} hidden={sheet.hidden} onDismiss={onClose} role="alertdialog" aria-label={t.removeProjectTitle(x.name)}>
      <h3>{t.removeProjectTitle(x.name)}</h3>
      <p>{t.removeProjectBody(x.sessions)}</p>
      <p className="sel">{x.cwd}</p>
      {(x.running ?? 0) > 0 && <p>{t.deleteStops()}</p>}
      {(x.busyTerminals ?? 0) > 0 && <p>{bi(`有 ${x.busyTerminals} 个繁忙终端会在移除前关闭。项目代码文件不会被删除。`, `${x.busyTerminals} busy terminal(s) will be closed first. Source files on disk will not be deleted.`)}</p>}
      {!(x.busyTerminals ?? 0) && <p>{bi("项目代码文件不会被删除。", "Source files on disk will not be deleted.")}</p>}
      <div className="sbtns">
        <Button autoFocus onClick={onClose}>{t.cancel()}</Button>
        <Button onClick={() => { onClose(); act(Versta.removeProject(x.cwd)); }}>{t.removeProject()}</Button>
        <Button danger onClick={() => { onClose(); act(Versta.deleteProjectData(x.cwd, true)); }}>{t.delete()}</Button>
      </div>
    </Sheet>
  );
}
