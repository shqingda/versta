import { useEffect, useRef, useState } from "react";
import { AlarmClock, Check, ChevronDown, ChevronsUpDown, CircleAlert, Search, SquarePen } from "lucide-react";
import { PanelLeft } from "./Icons";
import { messages as t } from "../locales";
import { Versta, type SessionRow } from "../mygo";
import { useView } from "../hooks";
import { transition, usePresence, vtName } from "../motion";
import { act } from "../actions";
import type { Collection } from "../store";

/** groupKey is what moves rows around the sidebar: their order and groups. */
const groupKey = (c: Collection<SessionRow> | undefined) =>
  c ? c.order.map((id) => id + ":" + c.byId[id]?.group).join(",") : "";

/**
 * useShownSessions follows the view's sessions, moving rows to new places
 * in a view transition when a session changes group or order. Other changes
 * (titles, times) apply as they come.
 */
function useShownSessions() {
  const sessions = useView((s) => s.sessions);
  const [shown, setShown] = useState(sessions);
  const key = useRef(groupKey(sessions));
  useEffect(() => {
    const next = groupKey(sessions);
    if (next === key.current) {
      setShown(sessions);
      return;
    }
    const first = key.current === "";
    key.current = next;
    if (first) setShown(sessions);
    else transition(() => setShown(sessions));
  }, [sessions]);
  return shown;
}

export function Sidebar({ open, onToggle }: { open: boolean; onToggle: () => void }) {
  const page = useView((s) => s.app?.page ?? "");
  const sessions = useShownSessions();
  const app = useView((s) => s.app);
  const rows = sessions ? sessions.order.map((id) => sessions.byId[id]!).filter(Boolean) : [];
  const waiting = rows.filter((r) => r.group === "waiting");
  const running = rows.filter((r) => r.group === "running");
  const recent = rows.filter((r) => r.group === "recent");
  const filtered = !!app?.filter;

  // Recent sessions are listed under their project unless one is picked.
  const byProject: { project: string; rows: SessionRow[] }[] = [];
  for (const r of recent) {
    const at = byProject.find((g) => g.project === r.project);
    if (at) at.rows.push(r);
    else byProject.push({ project: r.project, rows: [r] });
  }

  return (
    <>
      <aside className={`sb lg ${open ? "" : "m-off"}`} aria-hidden={!open || undefined} inert={!open || undefined}>
        <div className="sb-top" />
        <button className="row" onClick={() => act(Versta.newSession(""))}>
        <SquarePen />
        {t.newSession()}
        <span className="k">⌘N</span>
      </button>
      <button className="row" onClick={() => act(Versta.showPalette(true))}>
        <Search />
        {t.search()}
        <span className="k">⌘K</span>
      </button>
      <button className={`row ${page === "automations" ? "on" : ""}`} onClick={() => act(Versta.showAutomations(page !== "automations"))}>
        <AlarmClock />
        {t.automations()}
      </button>
      {rows.length > 0 || filtered ? <ProjectFilter /> : <div style={{ height: 14 }} />}
      <div className="list">
        {rows.length === 0 && (
          <>
            <div className="sec">{t.groupRecent()}</div>
            <div className="sbempty">{t.noSessions()}</div>
          </>
        )}
        {waiting.length > 0 && (
          <>
            <div className="sec">
              {t.groupWaiting()}
              <span className="c">{waiting.length}</span>
            </div>
            {waiting.map((r) => (
              <Session key={r.id} row={r} />
            ))}
          </>
        )}
        {running.length > 0 && (
          <>
            <div className="sec">{t.groupRunning()}</div>
            {running.map((r) => (
              <Session key={r.id} row={r} />
            ))}
          </>
        )}
        {recent.length > 0 && <div className="sec">{t.groupRecent()}</div>}
        {byProject.map((g) => (
          <div key={g.project}>
            {!filtered && <div className="grp">{g.project}</div>}
            {g.rows.map((r) => (
              <Session key={r.id} row={r} />
            ))}
          </div>
        ))}
      </div>
      <button className="acct" title={t.openSettings() + " ⌘,"} onClick={() => act(Versta.openSettings())}>
        {app?.account ? (
          <>
            <span className="avatar">{initials(app.account)}</span>
            <span className="nm ell">{app.account}</span>
            {app.plan && <span className="pl">· {app.plan}</span>}
          </>
        ) : (
          <span className="nm">{t.settings()}</span>
        )}
        <ChevronDown style={{ width: 13, height: 13, color: "var(--label2)", marginLeft: "auto" }} />
      </button>
    </aside>
    {open && (
      <span className="sb-toggle gcap lg">
        <button title={t.hideSidebar() + " ⌘B"} onClick={onToggle}>
          <PanelLeft />
        </button>
      </span>
    )}
    </>
  );
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/);
  const s = parts.length > 1 ? parts[0]![0]! + parts[1]![0]! : name.slice(0, 2);
  return s.toUpperCase();
}

function Session({ row }: { row: SessionRow }) {
  const style = { viewTransitionName: vtName("ses", row.id) } as React.CSSProperties;
  const open = () => act(Versta.openSession(row.id));
  if (row.group === "waiting") {
    return (
      <button className={`ses two mrow ${row.selected ? "on" : ""}`} style={style} onClick={open}>
        <span className="wd" />
        <div className="tx">
          <div className="ell">{row.title}</div>
          <div className="s ell">
            {row.project} · <b>{row.waiting}</b>
          </div>
        </div>
      </button>
    );
  }
  return (
    <button className={`ses mrow ${row.selected ? "on" : ""}`} style={style} onClick={open} title={row.title}>
      {row.unread && <span className="ud" aria-label="unread" />}
      <span className="ell">{row.title}</span>
      <span className="tr">
        {row.group === "running" ? <span className="spin" /> : row.failed ? <CircleAlert /> : row.ago}
      </span>
    </button>
  );
}

function ProjectFilter() {
  const app = useView((s) => s.app);
  const projects = useView((s) => s.projects);
  const [open, setOpen] = useState(false);
  const menu = usePresence(open ? true : null);
  const current = app?.filter ? projects?.byId[app.filter] : undefined;
  const pick = (cwd: string) => {
    setOpen(false);
    act(Versta.filterProject(cwd));
  };
  useEffect(() => {
    if (!open) return;
    const close = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    const away = () => setOpen(false);
    window.addEventListener("keydown", close);
    window.addEventListener("pointerdown", away);
    return () => {
      window.removeEventListener("keydown", close);
      window.removeEventListener("pointerdown", away);
    };
  }, [open]);
  return (
    <div className="pfilter">
      <button className={`popup ${app?.filter ? "on" : ""} ${open ? "open" : ""}`} onClick={() => setOpen(!open)} aria-expanded={open}>
        {current?.name ?? t.allProjects()}
        <ChevronsUpDown className="ud" />
      </button>
      {menu.shown && (
        <div className="pop lg menu m-pop" ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
          <button className="pi" onClick={() => pick("")}>
            <span className="ck">{!app?.filter && <Check />}</span>
            {t.allProjects()}
          </button>
          <hr />
          {projects?.order.map((cwd) => {
            const p = projects.byId[cwd]!;
            return (
              <button key={cwd} className="pi" onClick={() => pick(cwd)} title={cwd}>
                <span className="ck">{p.selected && <Check />}</span>
                <span className="ell">{p.name}</span>
                <span className="n">{p.sessions}</span>
              </button>
            );
          })}
          <hr />
          <button
            className="pi"
            onClick={() => {
              setOpen(false);
              act(Versta.showArchived(!app?.showArchived));
            }}
          >
            <span className="ck">{app?.showArchived && <Check />}</span>
            {t.showArchived()}
          </button>
          <button
            className="pi"
            onClick={() => {
              setOpen(false);
              act(Versta.chooseFolder());
            }}
          >
            <span className="ck" />
            {t.addProject()}
          </button>
        </div>
      )}
    </div>
  );
}
