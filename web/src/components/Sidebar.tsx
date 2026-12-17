import { composing } from "../keys";
import { Field, IconButton, Menu, MenuItem, Popover, ToolButton, ToolGroup, UndoNote, transition, usePresence, vtName } from "@versta/ui";
import { DeleteSession, RemoveProject } from "./DeleteSession";
import { useEffect, useRef, useState } from "react";
import { AlarmClock, Check, ChevronDown, ChevronRight, ChevronUp, Ellipsis, ExternalLink, Folder, FolderPlus, Plus, RefreshCw, Settings, ChevronsUpDown, CircleAlert, Search, SquarePen } from "lucide-react";
import { PanelLeft } from "./Icons";
import { messages as t } from "../locales";
import { bi } from "../prefs";
import { Versta, type ProjectRemovalInfo, type SessionRow } from "../mygo";
import { useView, useDismiss } from "../hooks";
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
  const recent = rows.filter((r) => r.group === "recent" || r.group === "running");
  const archived = rows.filter((r) => r.group === "archived");
  const [menu, setMenu] = useState<{x: number; y: number; cwd: string; engines?: boolean; row?: SessionRow}>();
  const [editing, edit] = useState("");
  const [deleting, setDeleting] = useState<SessionRow | null>(null);
  const [removingProject, setRemovingProject] = useState<ProjectRemovalInfo | null>(null);
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>(() => {
    try {
      return JSON.parse(localStorage.getItem("versta.collapsedProjects") ?? "{}") as Record<string, boolean>;
    } catch {
      return {};
    }
  });
  const toggleProject = (cwd: string) => {
    setCollapsed((prev) => {
      const next = { ...prev, [cwd]: !prev[cwd] };
      try { localStorage.setItem("versta.collapsedProjects", JSON.stringify(next)); } catch {}
      return next;
    });
  };
  useDismiss(!!menu, () => setMenu(undefined));
  const row = menu?.row;
  const projects = useView(s => s.projects);
  function context(e: React.MouseEvent | React.KeyboardEvent, cwd: string, row?: SessionRow) {
    e.preventDefault();
    if (e.type === "click" && menu?.row && menu.row.id === row?.id) return setMenu(undefined);
    const root = e.currentTarget.closest(".win")! as HTMLElement;
    const scale = root.offsetWidth / root.getBoundingClientRect().width;
    const rect = e.currentTarget.getBoundingClientRect();
    const [x, y] = "clientX" in e && e.type !== "click" ? [e.clientX, e.clientY] : [rect.left, rect.bottom];
    setMenu({x: x * scale, y: y * scale, cwd, row});
  }
  // With one project to show, its name is the list's title.
  const single = !!app?.filter || projects?.order.length === 1;
  const renderSession = (r: SessionRow) => editing === r.id ?
    <Field key={r.id} small className="sb-rename" autoFocus defaultValue={r.title} aria-label={t.rename()} onFocus={e => e.target.select()}
      onBlur={e => {
        edit("");
        const title = e.target.value.trim();
        if (title && title !== r.title) act(Versta.rename(r.id, title));
      }} onKeyDown={e => {
        if (composing(e.nativeEvent)) return;
        if (e.key === "Escape") e.currentTarget.value = r.title;
        if (e.key === "Escape" || e.key === "Enter") { e.stopPropagation(); e.currentTarget.blur(); }
      }} /> :
    <Session key={r.id} row={r} single={single} menu={row?.id === r.id} context={e => context(e, r.cwd, r)} />;
  const loading = !app || app.connection === "starting" || app.connection === "syncing";

  // No-project conversations live in their own clean section; project sessions are grouped by folder.
  const general = recent.filter((r) => !r.project);
  const byProject: { project: string; cwd: string; rows: SessionRow[] }[] = [];
  for (const r of recent) {
    if (!r.project) continue;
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
      {projects?.order.length || rows.length > 0 || app?.filter || app?.showArchived || app?.connection === "ready" ? <ProjectFilter /> : <div style={{ height: 14 }} />}
      <div className="list">
        {rows.length === 0 && loading && <RowBones />}
        {rows.length === 0 && !loading && (
          <div className="sbempty">{t.noSessions()}</div>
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
        {general.length > 0 && !app?.filter && (
          <div>
            <div className="sec project-sec">
              <span className="grow ell">{bi("无项目对话", "Conversations")}</span>
              <IconButton title={t.newSession()} onClick={() => act(Versta.newSession("__no_project__"))}><Plus /></IconButton>
            </div>
            {general.map(renderSession)}
          </div>
        )}
        {byProject.map((g) => {
          const isCollapsed = !single && !!collapsed[g.cwd];
          return (
            <div key={g.cwd}>
              {!single ? <div className="sec project-sec" title={g.cwd} onContextMenu={e => context(e, g.cwd)}>
                <button type="button" className="grow ell" style={{ display: "flex", alignItems: "center", gap: 6, background: "none", border: 0, color: "inherit", font: "inherit", padding: 0, textAlign: "left", cursor: "pointer" }}
                  aria-expanded={!isCollapsed} onClick={() => toggleProject(g.cwd)}>
                  {isCollapsed ? <ChevronRight size={13} /> : <ChevronDown size={13} />}
                  <Folder size={14} style={{ flex: "none", opacity: 0.72 }} />
                  <span className="ell">{g.project}</span>
                  {isCollapsed && <span className="c">{g.rows.length}</span>}
                </button>
                <IconButton title={t.newSession()} onClick={() => act(Versta.newSession(g.cwd))}><Plus /></IconButton>
              </div> : waiting.length > 0 && <div className="sec">{t.groupRecent()}</div>}
              {!isCollapsed && g.rows.map(renderSession)}
            </div>
          );
        })}
        {archived.length > 0 && <div className="sec">{t.archived()}</div>}
        {archived.map(renderSession)}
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
        <MenuItem onClick={() => act(Versta.revealInFinder(menu.cwd))}>{t.revealInFinder()}</MenuItem>
        <hr />
        <MenuItem onClick={() => act(Versta.projectRemovalInfo(menu.cwd).then((info) => { if (info) setRemovingProject(info); }))}>{t.removeProject()}</MenuItem>
      </>}
    </Menu>}
    <DeleteSession session={deleting} onClose={() => setDeleting(null)} />
    <RemoveProject info={removingProject} onClose={() => setRemovingProject(null)} />
    {app?.undoArchive && <UndoNote label={app.undoLabel ?? ""} action={t.undo()} onClick={() => act(Versta.archive(app.undoArchive!, false))} />}
    </>
  );
}


/** Session is a row of the list. What can be done to it is behind the button that takes the place of its time under the pointer, and a right click. */
function Session({ row, single, menu, context }: { row: SessionRow; single: boolean; menu: boolean; context: (e: React.MouseEvent | React.KeyboardEvent) => void }) {
  const two = row.group === "waiting";
  return (
    <div className={`ses mrow ${two ? "two" : ""} ${row.selected ? "on" : ""} ${row.archived ? "away" : ""} ${menu ? "menued" : ""}`}
      style={{ viewTransitionName: vtName("ses", row.id) } as React.CSSProperties} onContextMenu={context}>
      <button className="open" aria-current={row.selected} aria-haspopup="menu" title={row.archived ? `${row.title} · ${row.project}` : row.title}
        onClick={() => act(Versta.openSession(row.id))}
        onKeyDown={(e) => { if (e.key === "ContextMenu" || (e.shiftKey && e.key === "F10")) context(e); }}>
        {two ? (
          <span className="tx">
            <span className="ell">{row.title}</span>
            <span className="s ell">{!single && `${row.project} · `}<b>{row.waiting}</b></span>
          </span>
        ) : <>
          <span className="ell">{row.title}</span>
          <span className="tr">
            {row.unread && <span className="ud" aria-label={t.unread()} />}
            {row.group === "running" ? <span className="spin" /> : row.failed ? <CircleAlert /> : row.ago}
          </span>
        </>}
      </button>
      <IconButton className="more" tabIndex={-1} title={t.sessionMenu()} aria-haspopup="menu" aria-expanded={menu} onPointerDown={(e) => e.stopPropagation()} onClick={context}>
        <Ellipsis />
      </IconButton>
    </div>
  );
}

function ProjectFilter() {
  const app = useView((s) => s.app);
  const projects = useView((s) => s.projects);
  const [open, setOpen] = useState(false);
  const menu = usePresence(open ? true : null);
  const current = projects?.byId[app?.filter || (projects.order.length === 1 ? projects.order[0]! : "")];
  const pick = (cwd: string) => {
    setOpen(false);
    act(Versta.filterProject(cwd));
  };
  useDismiss(open, () => setOpen(false));
  return (
    <div className="pfilter">
      <button className={`popup ${open ? "open" : ""}`} onPointerDown={(e) => e.stopPropagation()} onClick={() => setOpen(!open)} aria-expanded={open}>
        <span className="ell">{current?.name ?? t.allProjects()}</span>
        <ChevronsUpDown className="ud" />
      </button>
      <IconButton className="pfilter-add" title={t.chooseFolder()} onClick={() => act(Versta.chooseFolder())}>
        <FolderPlus size={15} />
      </IconButton>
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
  const accounts = app?.accounts ?? [];
  const canOpen = !!q || accounts.length > 1;
  useDismiss(open, () => setOpen(false));
  // Switching provider with the popover open reads the new one's quota (the
  // saved reading shows at once; a fresh one is not read again).
  const accountId = app?.accountId;
  const shown = useRef(accountId);
  useEffect(() => {
    if (open && shown.current !== accountId) act(Versta.quotaOpened());
    shown.current = accountId;
  }, [open, accountId]);
  const settings = () => { setOpen(false); act(Versta.openSettings()); };
  const title = t.openSettings() + " ⌘,";
  return (
    <div className="acct">
      <button className="acct-info" aria-expanded={canOpen ? open : undefined}
        title={q ? q.summary || app?.account : title}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={() => {
          if (!canOpen) return settings();
          if (!open) act(Versta.quotaOpened());
          setOpen(!open);
        }}>
        <span className="acct-text">
          <span className="nm ell">{app?.account || t.settings()}</span>
          {app?.plan && <span className="pl ell">· {app.plan}</span>}
        </span>
        {q?.percent != null && <svg className="quota-ring" viewBox="0 0 20 20" aria-label={q.summary}>
          <circle cx="10" cy="10" r="8" opacity=".2" />
          <circle cx="10" cy="10" r="8" pathLength="100" strokeDasharray={q.percent + " 100"} />
        </svg>}
        {canOpen && <ChevronUp aria-hidden />}
      </button>
      <IconButton title={title} onClick={settings}><Settings /></IconButton>
      {open && canOpen && (
        <Popover className="ctxpop quota-pop" role="dialog" aria-label={t.usageQuota()}
          onPointerDown={e => e.stopPropagation()}>
          <div className="acct-head">
            {accounts.length > 1 ? (
              <select
                className="popup box acct-select"
                aria-label={bi("切换账号", "Switch provider")}
                value={app?.accountId ?? ""}
                onChange={(e) => {
                  const next = e.target.value;
                  if (next && next !== app?.accountId) {
                    act(Versta.setAccount(next));
                  }
                }}
              >
                {accounts.map((a) => (
                  <option key={a.id} value={a.id}>{a.name}</option>
                ))}
              </select>
            ) : (
              <b className="nm ell">{app?.account}</b>
            )}
            {app?.plan && <span className="pl ell">· {app.plan}</span>}
          </div>
          {q?.summary && <div className="cquota">
            <div className="chead">
              <b>{q.label}</b>
              <IconButton disabled={q.loading} title={t.quotaRefresh()} onClick={() => act(Versta.refreshQuota())}>
                <RefreshCw className={q.loading ? "spin-icon" : undefined} />
              </IconButton>
            </div>
            <div className={q.percent == null ? "cquota-msg" : undefined} aria-live="polite">{q.summary}</div>
            {q.percent != null && <div className="meter"><i style={{ width: q.percent + "%" }} /></div>}
            {q.detail && <div className="cnote">{q.detail}</div>}
            {q.updated && <div className="cnote">{t.quotaUpdated()} {q.updated}</div>}
          </div>}
          {q?.url && <button className="popup" onClick={() => { setOpen(false); act(Versta.openLink(q.url!)); }}>
            {t.quotaVisit()} <ExternalLink />
          </button>}
        </Popover>
      )}
    </div>
  );
}
