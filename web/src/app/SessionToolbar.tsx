import { useControl } from "../hooks";
import { Button, ToolButton } from "@versta/ui";
import { useState } from "react";
import { ListTree, Pencil } from "lucide-react";
import { PanelRight } from "../components/Icons";
import { messages as t } from "../locales";
import { bi } from "../prefs";
import { Versta } from "../mygo";
import { useView } from "../hooks";
import { act } from "../actions";
import { composing } from "../keys";
import { ActionError } from "../components/ActionError";
import { SessionMenu } from "../components/SessionMenu";
import { Find } from "../components/Find";
import { Bone } from "../components/Bones";
import { Clock, State } from "../components/State";

export function SessionToolbar({ title, overview, onOverview }: { title: string; overview?: boolean; onOverview?: () => void }) {
  const app = useView((s) => s.app);
  const current = useView((s) => s.current);
  const inspector = useView((s) => s.inspector);
  const filled = useView((s) => s.items.order.length > 0); // else placeholders say it is loading
  const [renameId, setRenameId] = useState("");
  const beginRename = () => setRenameId(current?.id ?? "");
  const running = current?.state === "running";
  useControl("rename", beginRename);
  const changes = current?.changes;
  return (
    <div className="tb">
      {current?.find ? <Find find={current.find} /> : <div className="tt">
        {current && renameId === current.id ? (
          <input
            className="rename"
            aria-label={t.rename()}
            autoFocus
            defaultValue={current.title}
            onFocus={(e) => e.currentTarget.select()}
            onBlur={(e) => {
              setRenameId("");
              const next = e.currentTarget.value.trim();
              if (next && next !== current.title) act(Versta.rename(current.id, next));
            }}
            onKeyDown={(e) => {
              if (composing(e.nativeEvent)) return;
              if (e.key === "Escape") e.currentTarget.value = current.title;
              if (e.key === "Enter" || e.key === "Escape") {
                e.stopPropagation();
                e.currentTarget.blur();
              }
            }}
          />
        ) : (
          <div className="session-name">
            <b className="ell" onDoubleClick={beginRename}>{title || <Bone w={140} />}</b>
            {current && <button className="ib" title={t.rename()} aria-label={t.rename()} onClick={beginRename}><Pencil /></button>}
          </div>
        )}
        {running && (
          <span className="turn-activity" title={current.activity || t.runningNow()}>
            <State mark="run" label={current.activity || t.runningNow()} />
            {current.since ? <Clock since={current.since} className="turn-clock tnum" pad /> : null}
            <span className="ell" aria-hidden="true">{current.activity || t.runningNow()}</span>
          </span>
        )}
        {current?.asking && <span className="asking"><State mark="ask" />{current.asking}</span>}
      </div>}
      <div className="tb-end">
        <ActionError key={current?.id} message={app?.error} />
        {app && (app.connection === "disconnected" || (app.connection !== "ready" && filled)) && (
          <span className="conn">
            {app.connection === "disconnected" ? <Button small title={t.disconnectedNote()} onClick={() => act(Versta.reconnect())}>{t.reconnect()}</Button> : <span className="spin" />}
          </span>
        )}
        {current && (
          <>
            {changes && (
              <button className="popup tnum" title={t.showChanges()} aria-label={`${t.showChanges()} +${changes.added} −${changes.removed}`} onClick={() => act(Versta.showInspector(true, "session"))}>
                <span className="add">+{changes.added}</span>
                <span className="del">−{changes.removed}</span>
              </button>
            )}
            <SessionMenu current={current} onRename={beginRename}>
              {onOverview && <ToolButton
                className={overview ? "on" : ""}
                title={bi("概览", "Overview")}
                onClick={onOverview}
              >
                <ListTree />
              </ToolButton>}
              <ToolButton
                className={inspector ? "on" : ""}
                title={t.toggleInspector() + " ⇧⌘B"}
                onClick={() => act(Versta.showInspector(!inspector, inspector?.scope ?? ""))}
              >
                <PanelRight />
              </ToolButton>
            </SessionMenu>
          </>
        )}
      </div>
    </div>
  );
}
