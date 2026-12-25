import { AgentMenu } from "./AgentMenu";
import { composing } from "../keys";
import { Field, Fold, IconButton, Menu, MenuItem, ToolButton, ToolGroup, UndoNote } from "@versta/ui";
import { DeleteSession, RemoveProject } from "./DeleteSession";
import { useCallback, useState } from "react";
import { AlarmClock, ChevronRight, Ellipsis, Folder, FolderOpen, Plus, X, Search, SquarePen } from "lucide-react";
import { PanelLeft } from "./Icons";
import { messages as t } from "../locales";
import { bi } from "../prefs";
import { Versta, type ProjectRemovalInfo, type SessionRow, type SnoozeChoice } from "../mygo";
import { useView, useDismiss } from "../hooks";
import { act } from "../actions";
import { RowBones } from "./Bones";
import { ProjectFilter } from "./sidebar/ProjectFilter";
import { AccountFooter } from "./sidebar/AccountFooter";
import { Session } from "./sidebar/SessionRow";
import { useShownSessions } from "./sidebar/useShownSessions";
import { groupSessions } from "./sidebar/SessionList";

export function Sidebar({ open, onToggle }: { open: boolean; onToggle: () => void }) {
  const page = useView((s) => s.app?.page ?? "");
  const sessions = useShownSessions();
  const app = useView((s) => s.app);
  const rows = sessions ? sessions.order.map((id) => sessions.byId[id]!).filter(Boolean) : [];
  const { waiting, snoozed, archived, general, byProject } = groupSessions(rows);
  const [menu, setMenu] = useState<{x: number; y: number; cwd: string; engines?: boolean; row?: SessionRow; snooze?: SnoozeChoice[]}>();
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
  const projectMenu = !!menu && !row && !menu.engines;
  const revealProject = (cwd: string) => {
    setMenu(undefined);
    act(Versta.revealInFinder(cwd));
  };
  const projects = useView(s => s.projects);
  const context = useCallback((e: React.MouseEvent | React.KeyboardEvent, cwd: string, row?: SessionRow) => {
    e.preventDefault();
    if (e.type === "click" && menu?.cwd === cwd && menu.row?.id === row?.id) return setMenu(undefined);
    const rect = e.currentTarget.getBoundingClientRect();
    const [x, y] = "clientX" in e && e.type !== "click" ? [e.clientX, e.clientY] : [rect.left, rect.bottom];
    setMenu({ x, y, cwd, row });
  }, [menu]);
  const single = !!app?.filter;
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
    <Session key={r.id} row={r} single={single} menu={row?.id === r.id} openMenu={context} />;
  const engine = useView(s => s.current?.engineId ?? "");
  const provider = useView(s => s.current?.provider);
  const multiple = !!app?.engines;
  const showAgents = (e: React.MouseEvent) => {
    if (!multiple) return;
    e.preventDefault();
    const rect = e.currentTarget.getBoundingClientRect();
    setMenu(menu?.engines ? undefined : { x: rect.left, y: rect.bottom, cwd: "", engines: true });
  };
  const loading = !app || app.connection === "starting" || app.connection === "syncing";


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
      <button className="row" onContextMenu={showAgents} onClick={() => act(Versta.newSession(""))}>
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
        {byProject.map((g) => {
          const menuOpen = menu?.cwd === g.cwd && !menu.row;
          const isCollapsed = !single && !!collapsed[g.cwd];
          const FolderIcon = isCollapsed ? Folder : FolderOpen;
          return (
            <div key={g.cwd} className={single ? undefined : "project-group"}>
              {!single ? <div className="sec project-sec" data-menu-open={menuOpen || undefined} title={g.cwd} onContextMenu={e => context(e, g.cwd)}>
                <button type="button" className="grow ell project-toggle"
                  aria-expanded={!isCollapsed} onClick={() => toggleProject(g.cwd)}>
                  <FolderIcon size={16} />
                  <span className="ell">{g.project}</span>
                </button>
                <IconButton className="project-more" title={bi("项目菜单", "Project menu")}
                  aria-haspopup="menu" aria-expanded={menuOpen} onPointerDown={e => e.stopPropagation()}
                  onClick={e => context(e, g.cwd)}><Ellipsis /></IconButton>
                <IconButton title={t.newSession()} onClick={() => {
                  setMenu(undefined);
                  if (isCollapsed) toggleProject(g.cwd);
                  act(Versta.newSession(g.cwd));
                }}><SquarePen /></IconButton>
              </div> : waiting.length > 0 && <div className="sec">{t.groupRecent()}</div>}
              <Fold open={!isCollapsed}>{g.rows.map(renderSession)}</Fold>
            </div>
          );
        })}
        {general.length > 0 && !app?.filter && (
          <div>
            <div className="sec conversations-sec">
              <span className="grow ell">{bi("对话", "Conversations")}</span>
              <IconButton title={t.newSession()} onClick={() => act(Versta.newSession("__no_project__"))}><Plus /></IconButton>
            </div>
            {general.map(renderSession)}
          </div>
        )}
        {snoozed.length > 0 && <div className="sec">{t.snooze()}</div>}
        {snoozed.map(renderSession)}
        {archived.length > 0 && <div className="sec">{t.archived()}</div>}
        {archived.map(renderSession)}
      </div>
      <AccountFooter />
    </aside>
    {menu && <Menu className={`menu sidebar-menu${projectMenu ? " project-menu" : ""}`}
      onKeyDown={e => {
        if (!projectMenu || e.nativeEvent.isComposing || e.metaKey || e.ctrlKey || e.altKey || e.key.toLowerCase() !== "o") return;
        e.preventDefault();
        e.stopPropagation();
        revealProject(menu.cwd);
      }}
      point={menu} onPointerDown={e => e.stopPropagation()} onClick={() => { if (!menu.engines) setMenu(undefined); }}>
      {menu.engines ? <AgentMenu agents={app?.engines ?? []} current={menu.cwd ? undefined : engine} provider={menu.cwd ? undefined : provider}
        back={menu.cwd ? () => setMenu({ ...menu, engines: false }) : undefined}
        pick={(a, p) => {
          if (menu.cwd && collapsed[menu.cwd]) toggleProject(menu.cwd);
          setMenu(undefined);
          act(Versta.newWithAgent(menu.cwd, a.id, p?.id ?? ""));
        }} /> : row && menu.snooze ? menu.snooze.map(c =>
        <MenuItem key={c.id} onClick={() => act(Versta.snooze(row.id, c.id))}>{c.name}<span className="r">{c.time}</span></MenuItem>) : row ? <>
        <MenuItem onClick={() => edit(row.id)}>{t.rename()}</MenuItem>
        <MenuItem onClick={() => act(Versta.pin(row.id, !row.pinned))}>{row.pinned ? t.unpin() : t.pin()}</MenuItem>
        <MenuItem onClick={() => act(Versta.markUnread(row.id, !(row.unread || row.failed)))}>{row.unread || row.failed ? t.markRead() : t.markUnread()}</MenuItem>
        <MenuItem onClick={() => act(Versta.archive(row.id, !row.archived))}>{row.archived ? t.unarchive() : t.archive()}</MenuItem>
        {row.group === "snoozed" ? <MenuItem onClick={() => act(Versta.snooze(row.id, ""))}>{t.unsnooze()}</MenuItem> :
          !row.archived && <MenuItem onClick={e => {
            e.stopPropagation();
            act(Versta.snoozeChoices().then(snooze => setMenu(m => m?.row?.id === row.id ? { ...m, snooze } : m)));
          }}>{t.snooze()}<ChevronRight className="r" /></MenuItem>}
        <hr />
        <MenuItem danger onClick={() => setDeleting(row)}>{t.deleteSession()}</MenuItem>
      </> : <>
        <MenuItem onClick={() => {
          if (collapsed[menu.cwd]) toggleProject(menu.cwd);
          act(Versta.newSession(menu.cwd));
        }}><SquarePen />{t.newSession()}</MenuItem>
        {multiple && <MenuItem onClick={e => {
          e.stopPropagation();
          setMenu({ ...menu, engines: true });
        }}>{bi("选择 Agent 新建…", "New with agent…")}<ChevronRight className="r" /></MenuItem>}
        <MenuItem aria-keyshortcuts="O" onClick={() => revealProject(menu.cwd)}>
          <FolderOpen />{t.revealInFinder()}<span className="r">O</span>
        </MenuItem>
        <hr />
        <MenuItem onClick={() => act(Versta.projectRemovalInfo(menu.cwd).then((info) => { if (info) setRemovingProject(info); }))}><X />{t.removeProject()}</MenuItem>
      </>}
    </Menu>}
    <DeleteSession session={deleting} onClose={() => setDeleting(null)} />
    <RemoveProject info={removingProject} onClose={() => setRemovingProject(null)} />
    {app?.undoArchive && <UndoNote label={app.undoLabel ?? ""} action={t.undo()} onClick={() => act(Versta.archive(app.undoArchive!, false))} />}
    </>
  );
}
