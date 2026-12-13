import { composing } from "../keys";
import { Field, IconButton, Menu, MenuItem, Popover, UndoNote } from "./UI";
import { DeleteSession } from "./DeleteSession";
import { ToolButton, ToolGroup } from "./Tools";
import { useEffect, useRef, useState } from "react";
import { AlarmClock, Check, ChevronUp, ExternalLink, RefreshCw, Settings, ChevronsUpDown, CircleAlert, Search, SquarePen } from "lucide-react";
import { PanelLeft } from "./Icons";
import { messages as t } from "../locales";
import { Versta, type SessionRow } from "../mygo";
import { useView, useDismiss } from "../hooks";
import { transition, usePresence, vtName } from "../motion";
import { act } from "../actions";
import { RowBones } from "./Bones";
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
  const [menu, setMenu] = useState<{x: number; y: number; cwd: string; engines?: boolean; row?: SessionRow}>();
  const [editing, edit] = useState("");
  const [deleting, setDeleting] = useState<SessionRow | null>(null);
  useDismiss(!!menu, () => setMenu(undefined));
  const row = menu?.row;
  const projects = useView(s => s.projects);
  function context(e: React.MouseEvent | React.KeyboardEvent, cwd: string, row?: SessionRow) {
    e.preventDefault();
    const root = e.currentTarget.closest(".win")! as HTMLElement;
    const scale = root.offsetWidth / root.getBoundingClientRect().width;
    const rect = e.currentTarget.getBoundingClientRect();
    const [x, y] = "clientX" in e ? [e.clientX, e.clientY] : [rect.left, rect.bottom];
    setMenu({x: x * scale, y: y * scale, cwd, row});
  }
  const renderSession = (r: SessionRow) => editing === r.id ?
    <Field key={r.id} small autoFocus defaultValue={r.title} aria-label={t.rename()} onFocus={e => e.target.select()}
      onBlur={e => {
        edit("");
        const title = e.target.value.trim();
        if (title && title !== r.title) act(Versta.rename(r.id, title));
      }} onKeyDown={e => {
        if (composing(e.nativeEvent)) return;
        if (e.key === "Escape") e.currentTarget.value = r.title;
        if (e.key === "Escape" || e.key === "Enter") { e.stopPropagation(); e.currentTarget.blur(); }
      }} /> :
    <Session key={r.id} row={r} context={e => context(e, r.cwd, r)} />;
  const filtered = !!app?.filter;
  const loading = !app || app.connection === "starting" || app.connection === "syncing";

  // Recent sessions are listed under their project unless one is picked.
  const byProject: { project: string; cwd: string; rows: SessionRow[] }[] = [];
  for (const r of recent) {
    const at = byProject.find((g) => g.cwd === r.cwd);
    if (at) at.rows.push(r);
    else byProject.push({ project: r.project, cwd: r.cwd, rows: [r] });
  }

  return (
    <>
    <aside className={`sb lg ${open ? "" : "m-off"}`} aria-hidden={!open || undefined} inert={!open || undefined}>
      <div className="sb-top">
        <ToolGroup>
          <ToolButton title={t.hideSidebar() + " ⌘B"} onClick={onToggle}>
            <PanelLeft />
          </ToolButton>
        </ToolGroup>
      </div>
      <button className="row" aria-haspopup={app?.engines ? "menu" : undefined} onClick={e => {
        if (!app?.engines) return act(Versta.newSession(""));
        const rect = e.currentTarget.getBoundingClientRect();
        const root = e.currentTarget.closest(".win") as HTMLElement;
        const scale = root.offsetWidth / root.getBoundingClientRect().width;
        setMenu({ x: rect.left * scale, y: rect.bottom * scale, cwd: "", engines: true });
      }}>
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
      {projects?.order.length || rows.length > 0 || filtered || app?.showArchived || app?.connection === "ready" ? <ProjectFilter /> : <div style={{ height: 14 }} />}
      <div className="list">
        {rows.length === 0 && loading && <RowBones />}
        {rows.length === 0 && !loading && (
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
            {waiting.map(renderSession)}
          </>
        )}
        {running.length > 0 && (
          <>
            <div className="sec">{t.groupRunning()}</div>
            {running.map(renderSession)}
          </>
        )}
        {recent.length > 0 && <div className="sec">{t.groupRecent()}</div>}
        {byProject.map((g) => (
          <div key={g.cwd}>
            {!filtered && <div className="grp" title={g.cwd} onContextMenu={e => context(e, g.cwd)}>{g.project}</div>}
            {g.rows.map(renderSession)}
          </div>
        ))}
      </div>
      <AccountFooter />
    </aside>
    {menu && <Menu className="menu sidebar-menu" style={{left: menu.x, top: menu.y}}
      ref={el => {
        if (!el) return;
        const parent = el.offsetParent as HTMLElement;
        el.style.left = Math.max(0, Math.min(menu.x, parent.clientWidth - el.offsetWidth)) + "px";
        el.style.top = Math.max(0, Math.min(menu.y, parent.clientHeight - el.offsetHeight)) + "px";
      }} onPointerDown={e => e.stopPropagation()} onClick={() => setMenu(undefined)}>
      {menu.engines ? app?.engines?.map(a => (
        <MenuItem key={a.id} onClick={() => act(Versta.newWithEngine(a.id))}>
          {a.name}{app.defaultEngine === a.id && <span className="k">⌘N</span>}
        </MenuItem>
      )) : row ? <>
        <MenuItem onClick={() => edit(row.id)}>{t.rename()}</MenuItem>
        <MenuItem onClick={() => act(Versta.pin(row.id, !row.pinned))}>{row.pinned ? t.unpin() : t.pin()}</MenuItem>
        <MenuItem onClick={() => act(Versta.markUnread(row.id, !(row.unread || row.failed)))}>{row.unread || row.failed ? t.markRead() : t.markUnread()}</MenuItem>
        <MenuItem onClick={() => act(Versta.archive(row.id, !row.archived))}>{row.archived ? t.unarchive() : t.archive()}</MenuItem>
        <hr />
        <MenuItem danger onClick={() => setDeleting(row)}>{t.deleteSession()}</MenuItem>
      </> : <>
        <MenuItem onClick={() => act(Versta.newSession(menu.cwd))}>{t.newSession()}</MenuItem>
        <MenuItem onClick={() => act(Versta.removeProject(menu.cwd))}>{t.removeProject()}</MenuItem>
      </>}
    </Menu>}
    <DeleteSession session={deleting} onClose={() => setDeleting(null)} />
    {app?.undoArchive && <UndoNote label={app.undoLabel ?? ""} action={t.undo()} onClick={() => act(Versta.archive(app.undoArchive!, false))} />}
    </>
  );
}


function Session({ row, context }: { row: SessionRow; context: (e: React.MouseEvent | React.KeyboardEvent) => void }) {
  const style = { viewTransitionName: vtName("ses", row.id) } as React.CSSProperties;
  const open = () => act(Versta.openSession(row.id));
  const keys = {
    "aria-current": row.selected,
    "aria-haspopup": "menu" as const,
    onKeyDown: (e: React.KeyboardEvent) => {
      if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) context(e);
    },
  };
  if (row.group === "waiting") {
    return (
      <button className={`ses two mrow ${row.selected ? "on" : ""}`} style={style} {...keys} onContextMenu={context} onClick={open}>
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
    <button className={`ses mrow ${row.selected ? "on" : ""}`} style={style} {...keys} onContextMenu={context} onClick={open} title={row.title}>
      {row.unread && <span className="ud" aria-label={t.unread()} />}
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
        <Menu motion className="menu" ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
          <MenuItem onClick={() => pick("")}>
            <span className="ck">{!app?.filter && <Check />}</span>
            {t.allProjects()}
          </MenuItem>
          <hr />
          {projects?.order.map((cwd) => {
            const p = projects.byId[cwd]!;
            return (
              <MenuItem key={cwd} onClick={() => pick(cwd)} title={cwd}>
                <span className="ck">{p.selected && <Check />}</span>
                <span className="ell">{p.name}</span>
                <span className="n">{p.sessions}</span>
              </MenuItem>
            );
          })}
          <hr />
          <MenuItem

            onClick={() => {
              setOpen(false);
              act(Versta.showArchived(!app?.showArchived));
            }}
          >
            <span className="ck">{app?.showArchived && <Check />}</span>
            {t.showArchived()}
          </MenuItem>
          <MenuItem

            onClick={() => {
              setOpen(false);
              act(Versta.chooseFolder());
            }}
          >
            <span className="ck" />
            {t.addProject()}
          </MenuItem>
        </Menu>
      )}
    </div>
  );
}

function AccountFooter() {
  const app = useView(s => s.app);
  const [open, setOpen] = useState(false);
  const q = app?.quota;
  useDismiss(open, () => setOpen(false));
  useEffect(() => { setOpen(false); }, [app?.account]);
  const settings = () => { setOpen(false); act(Versta.openSettings()); };
  const title = t.openSettings() + " ⌘,";
  return (
    <div className="acct">
      <button className="acct-info" aria-expanded={q ? open : undefined}
        title={q ? q.summary || app?.account : title} onClick={() => q ? setOpen(!open) : settings()}>
        <span className="acct-text">
          <span className="nm ell">{app?.account || t.settings()}</span>
          {app?.plan && <span className="pl ell">· {app.plan}</span>}
        </span>
        {q?.percent != null && <svg className="quota-ring" viewBox="0 0 20 20" aria-label={q.summary}>
          <circle cx="10" cy="10" r="8" opacity=".2" />
          <circle cx="10" cy="10" r="8" pathLength="100" strokeDasharray={q.percent + " 100"} />
        </svg>}
        {q && <ChevronUp aria-hidden />}
      </button>
      <IconButton title={title} onClick={settings}><Settings /></IconButton>
      {open && q && (
        <Popover className="ctxpop quota-pop" role="dialog" aria-label={t.usageQuota()}
          onPointerDown={e => e.stopPropagation()}>
          <div className="acct-text">
            <b className="nm ell">{app?.account}</b>
            {app?.plan && <span className="pl ell">· {app.plan}</span>}
          </div>
          {q.model && <div className="l2 ell" title={q.model}>{q.model}</div>}
          {q.summary && <div className="cquota">
            <div className="chead">
              <b>{q.label}</b>
              <IconButton disabled={q.loading} title={t.quotaRefresh()} onClick={() => act(Versta.refreshQuota())}>
                {q.loading ? <span className="spin" /> : <RefreshCw />}
              </IconButton>
            </div>
            <div aria-live="polite">{q.summary}</div>
            {q.percent != null && <div className="meter"><i style={{ width: q.percent + "%" }} /></div>}
            {q.detail && <div className="cnote">{q.detail}</div>}
            {q.updated && <div className="cnote">{t.quotaUpdated()} {q.updated}</div>}
          </div>}
          {q.url && <button className="popup" onClick={() => { setOpen(false); act(Versta.openLink(q.url!)); }}>
            {t.quotaVisit()} <ExternalLink />
          </button>}
        </Popover>
      )}
    </div>
  );
}
