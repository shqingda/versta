import { useControl, useDismiss } from "../hooks";
import { AgentMenu, agentLabel } from "../components/AgentMenu";
import { Button, Menu, MenuItem, ToolButton, ToolGroup, usePresence } from "@versta/ui";
import { useEffect, useState } from "react";
import { ChevronDown, ListTree, Pencil } from "lucide-react";
import { PanelRight } from "../components/Icons";
import { messages as t } from "../locales";
import { bi } from "../prefs";
import { type AgentOption, type CurrentView, Versta } from "../mygo";
import { useView } from "../hooks";
import { act } from "../actions";
import { composing } from "../keys";
import { ActionError } from "../components/ActionError";
import { SessionMenu } from "../components/SessionMenu";
import { Find } from "../components/Find";
import { Bone } from "../components/Bones";

export function SessionToolbar({ title }: { title: string }) {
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
      {current?.find ? <Find find={current.find} /> : <div className="tt session">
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
        ) : current && app?.engines ? (
          <TitleMenu title={title} current={current} agents={app.engines} rename={beginRename} />
        ) : (
          <div className="session-name">
            <b className="ell" onDoubleClick={beginRename}>{title || <Bone w={140} />}</b>
            {current && <button className="ib" title={t.rename()} aria-label={t.rename()} onClick={beginRename}><Pencil /></button>}
          </div>
        )}
        {running && (
          <span>
            <span className="spin" />
            {t.runningNow()}
            {current.since ? <Elapsed since={current.since} /> : null}
          </span>
        )}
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
              <ToolGroup>
                <ToolButton count title={t.showChanges()} onClick={() => act(Versta.showInspector(true, "session"))}>
                  <b className="add">+{changes.added}</b>
                  <b className="del">−{changes.removed}</b>
                </ToolButton>
              </ToolGroup>
            )}
            <SessionMenu current={current} onRename={beginRename}>
              <ToolButton
                className={inspector?.tab === "summary" ? "on" : ""}
                title={bi("会话摘要", "Session summary")}
                onClick={() => act(inspector?.tab === "summary" ? Versta.showInspector(false, "") : Versta.showInspectorTab("summary"))}
              >
                <ListTree />
              </ToolButton>
              <ToolButton
                className={inspector && inspector.tab !== "summary" ? "on" : ""}
                title={t.toggleInspector() + " ⇧⌘B"}
                onClick={() => act(inspector?.tab === "summary" ? Versta.showInspectorTab("changes") : Versta.showInspector(!inspector, inspector?.scope ?? ""))}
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

/** TitleMenu is the session's title and agent: one button for switching the agent, and for renaming. */
function TitleMenu({ title, current, agents, rename }: { title: string; current: CurrentView; agents: AgentOption[]; rename: () => void }) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  const id = current.engineId ?? "";
  const agent = agentLabel(agents.find(a => a.id === id), current.provider) || current.external || "Ogma";
  return (
    <div className="title-menu">
      <button className={`popup glass ${open ? "open" : ""}`} title={t.switchAgent()} aria-haspopup="menu" aria-expanded={open}
        onPointerDown={e => e.stopPropagation()} onClick={() => setOpen(!open)} onDoubleClick={() => { setOpen(false); rename(); }}>
        <b className="ell">{title || <Bone w={140} />}</b>
        <span className="ell">{agent}</span>
        <ChevronDown aria-hidden />
      </button>
      {pop.shown && <Menu motion className="menu agent-pop" ref={pop.ref} hidden={pop.hidden} onPointerDown={e => e.stopPropagation()}>
        <AgentMenu agents={agents} current={id} provider={current.provider}
          pick={(a, p) => { setOpen(false); act(Versta.switchAgent(a.id, p?.id ?? "")); }}>
          {!current.start && <><hr /><MenuItem onClick={() => { setOpen(false); rename(); }}>{t.rename()}…</MenuItem></>}
        </AgentMenu>
      </Menu>}
    </div>
  );
}

/** Elapsed counts up from since (Unix ms) as " · 0:42", once a second. */
function Elapsed({ since }: { since: number }) {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, []);
  const s = Math.max(0, Math.floor((now - since) / 1000));
  const m = Math.floor(s / 60);
  const clock = m >= 60 ? `${Math.floor(m / 60)}:${String(m % 60).padStart(2, "0")}:${String(s % 60).padStart(2, "0")}` : `${m}:${String(s % 60).padStart(2, "0")}`;
  return <span className="tnum"> · {clock}</span>;
}
