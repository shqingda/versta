import { isMyGo } from "mygo-runtime";
import { useControl } from "./hooks";
import { Button, ToolButton, ToolGroup } from "@versta/ui";
import { type CSSProperties, useEffectEvent, useEffect, useState } from "react";
import { ChevronRight, Pencil, SquarePen } from "lucide-react";
import { PanelLeft, PanelRight } from "./components/Icons";
import { messages as t } from "./locales";
import { events, Versta } from "./mygo";
import { useView } from "./hooks";
import { act } from "./actions";
import { composing } from "./keys";
import { Sidebar } from "./components/Sidebar";
import { Dock } from "./components/dock/Dock";
import { SessionMenu } from "./components/SessionMenu";
import { shortcutFor, dispatchShortcut } from "./shortcuts";
import { Find } from "./components/Find";
import { part } from "./part";
import { Bone, TranscriptBones } from "./components/Bones";

const Rewind = part(() => import("./components/Rewind").then((m) => m.Rewind));
const AddAccount = part(() => import("./components/AddAccount").then((m) => m.AddAccount));
const Transcript = part(() => import("./components/transcript/Transcript").then((m) => m.Transcript), TranscriptBones);
const Inspector = part(() => import("./components/inspector/Inspector").then((m) => m.Inspector));
const Automations = part(() => import("./components/Automations").then((m) => m.Automations));
const Palette = part(() => import("./components/Palette").then((m) => m.Palette));

/** Stays true once flag has been true, so lazy panels keep exit animations. */
function useEver(flag: boolean | undefined): boolean {
  const [seen, setSeen] = useState(!!flag);
  if (flag && !seen) setSeen(true);
  return seen;
}

/**
 * App is the window: the sidebar, and the open session (or the page that
 * starts one) beside it. All it decides itself is what only changes the
 * look: whether the sidebar shows.
 */
export function App() {
  const [visible, setSidebar] = useState(true);
  const left = useView(s => s.app.sidebarWidth);
  const right = useView(s => s.app.inspectorWidth);
  const full = useView(s => s.inspector?.maximized);
  const [narrow, setNarrow] = useState(false);
  useEffect(() => {
    const el = document.querySelector<HTMLElement>(".win")!;
    const observer = new ResizeObserver(([entry]) => {
      const css = getComputedStyle(el);
      const min = (name: string) => parseFloat(css.getPropertyValue("--size-" + name));
      setNarrow(entry!.contentRect.width < min("sidebarMin") + min("sessionMin") + min("inspectorMin") + 2 * min("inset"));
    });
    observer.observe(el);
    return () => observer.disconnect();
  }, []);
  const rewind = useView(s => s.current?.rewind);
  const sessionId = useView(s => s.current?.id);
  const login = useView((s) => s.app.loginEntry);
  const [adding, setAdding] = useState(false);
  useEffect(() => { if (!login) setAdding(false); }, [login]);


  const dispatch = useEffectEvent((key: string) => dispatchShortcut(key, toggle));
  useControl("close-window", () => act(Versta.closeWindow()));
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const key = shortcutFor(e);
      if (!key) return;
      e.preventDefault();
      if (!e.repeat || key === "larger" || key === "smaller") dispatch(key);
    };
    const off = isMyGo() ? events.menuAction.on(key => dispatch(key)) : undefined;
    window.addEventListener("keydown", onKey);
    return () => { off?.(); window.removeEventListener("keydown", onKey); };
  }, []);
  // Once the window shows, get what a click or a key opens next.
  useEffect(() => {
    const id = setTimeout(() => {
      for (const p of [Transcript, Palette, Inspector, Automations]) void p.load().catch(() => {});
    }, 100);
    return () => clearTimeout(id);
  }, []);
  const inspector = useView((s) => !!s.inspector);
  const palette = useView((s) => !!s.palette);
  const page = useView((s) => s.app?.page ?? "");
  const fullFiles = useView(s => s.inspector?.maximized && s.inspector.tab === "files");
  const sidebar = visible && (full || !(inspector && narrow));
  const toggle = () => {
    if (full) return setSidebar(v => !v);
    if (narrow && inspector) act(Versta.showInspector(false, ""));
    setSidebar(!sidebar);
  };
  const loadInspector = useEver(inspector);
  const loadPalette = useEver(palette);

  return (
    <div className={`win ${sidebar ? "" : "nosb"} ${fullFiles ? "expanded-files" : full ? "maximized" : ""}`}
      style={{ "--left-pref": left ? left + "px" : undefined, "--right-pref": right ? right + "px" : undefined } as CSSProperties}>
      {sidebar && !full && <Divider side="left" />}
      {inspector && !full && <Divider side="right" />}
      <Sidebar open={sidebar} onToggle={toggle} />
      <WindowTools shown={!sidebar} onToggle={toggle} />
      <section className={`main ${inspector ? "with-insp" : ""}`}>
        {page === "automations" ? (
          <Automations />
        ) : (
          <Session onLogin={() => setAdding(true)} />
        )}
      </section>
      {rewind && sessionId && <Rewind key={rewind.seq} value={rewind} session={sessionId} />}
      {login && <AddAccount open={adding} s={login} onClose={() => setAdding(false)} />}
      {loadInspector && <Inspector />}
      {loadPalette && <Palette />}
    </div>
  );
}

/**
 * WindowTools stand beside the traffic lights while the sidebar is away.
 * They belong to the window and only fade, as buttons that came and went in
 * the title bar would push the title about while the sidebar slides.
 */
function WindowTools({ shown, onToggle }: { shown: boolean; onToggle: () => void }) {
  return (
    <ToolGroup className="win-tools" inert={!shown} aria-hidden={!shown}>
      <ToolButton title={t.showSidebar() + " ⌘B"} onClick={onToggle}>
        <PanelLeft />
      </ToolButton>
      <ToolButton title={t.newSession() + " ⌘N"} onClick={() => act(Versta.newSession(""))}>
        <SquarePen />
      </ToolButton>
    </ToolGroup>
  );
}

function Session({ onLogin }: { onLogin: () => void }) {
  const app = useView((s) => s.app);
  const current = useView((s) => s.current);
  const empty = useView((s) => s.items.order.length === 0);

  if (app && !app.cwd && !current) {
    return (
      <>
        <Toolbar onLogin={onLogin} title={t.newSession()} />
        <div className="empty">
          <h3>{t.pickProject()}</h3>
          <p>{t.pickProjectBody()}</p>
          <Button primary onClick={() => act(Versta.chooseFolder())}>
            {t.chooseFolder()}
          </Button>
          <div className="drop">{t.dropFolder()}</div>
        </div>
        <Dock tall />
      </>
    );
  }
  // Until the session's log is read, nothing says whether it has messages.
  const loading = empty && !current?.start && (!app || app.connection === "starting" || app.connection === "syncing");
  return (
    <>
      {loading ? (
        <TranscriptBones />
      ) : !current || empty ? (
        <div className="nhero">
          <h3>{t.askInProject(current?.project ?? app?.project ?? "")}</h3>
          {current?.start?.sub && <div className="sub">{current.start.sub}</div>}
          {!!current?.start?.starts.length && (
            <div className="starts">
              <div className="h">{t.startHere()}</div>
              <div className="form">
                {current.start.starts.map((st) => (
                  <button key={st.id} className="st" onClick={() => act(Versta.startWith(st.id))}>
                    <div>
                      <div className="t">{st.title}</div>
                      <div className="s">{st.detail}</div>
                    </div>
                    <ChevronRight className="chev" />
                  </button>
                ))}
              </div>
            </div>
          )}
          {!!current?.start?.commits?.length && (
            <div className="starts">
              <div className="h">{t.recentCommits()}</div>
              <div className="form">
                {current.start.commits.map((c) => (
                  <div key={c.hash} className="st" style={{ cursor: "default" }}>
                    <div className="ell">
                      <span className="t" style={{ fontFamily: "var(--mono)", marginRight: 8 }}>{c.hash.slice(0, 7)}</span>
                      <span className="s">{c.subject}</span>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
          {!!current?.start?.recent?.length && (
            <div className="starts">
              <div className="h">{t.tabFiles()}</div>
              <div className="form">
                {current.start.recent.map((p) => (
                  <button key={p} className="st" onClick={() => act(Versta.pickFile(p))}>
                    <div className="t ell" style={{ fontFamily: "var(--mono)" }}>{p}</div>
                    <ChevronRight className="chev" />
                  </button>
                ))}
              </div>
            </div>
          )}
        </div>
      ) : (
        <>
          <Transcript />
          <div className="edge" />
        </>
      )}
      <Toolbar onLogin={onLogin} title={current?.title ?? (loading ? "" : t.newSession())} />
      <Dock />
    </>
  );
}

function Toolbar({ title, onLogin }: { onLogin: () => void; title: string }) {
  const app = useView((s) => s.app);
  const current = useView((s) => s.current);
  const inspector = useView((s) => s.inspector);
  const filled = useView((s) => s.items.order.length > 0); // else placeholders say it is loading
  const [renameId, setRenameId] = useState("");
  const beginRename = () => setRenameId(current?.id ?? "");
  const running = current?.state === "running";
  useControl("rename", beginRename);
  const changes = current?.changes;
  // A session with nothing in it yet shows only its title.
  const fresh = !!current?.start;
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
        {current && !fresh && (
          <span>
            {running ? (
              <>
                <span className="spin" />
                {t.runningNow()}
                {current.since ? <Elapsed since={current.since} /> : null}
              </>
            ) : (
              current.subtitle
            )}
          </span>
        )}
      </div>}
      <div className="tb-end">
        {app?.loginEntry && <ToolGroup><ToolButton count onClick={onLogin}>{t.addAccount()}</ToolButton></ToolGroup>}
        {app?.error && <span className="err ell" title={app.error}>{app.error}</span>}
        {app && (app.connection === "disconnected" || (app.connection !== "ready" && filled)) && (
          <span className="conn">
            {app.connection === "disconnected" ? <Button small title={t.disconnectedNote()} onClick={() => act(Versta.reconnect())}>{t.reconnect()}</Button> : <span className="spin" />}
          </span>
        )}
        {current && !fresh && (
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

function Divider({ side }: { side: "left" | "right" }) {
  const left = side === "left";
  const prop = left ? "--left-preview" : "--right-preview";
  const save = (width: number) => act(Versta.updateSettings(left ? {sidebarWidth: width} : {inspectorWidth: width}));
  return <div className={`divider ${side}`} onDoubleClick={() => save(0)} onPointerDown={e => {
    if (e.button !== 0) return;
    const handle = e.currentTarget;
    const win = handle.parentElement!;
    const panel = win.querySelector<HTMLElement>(left ? ".sb" : ".insp")!;
    const start = e.clientX;
    const width = panel.offsetWidth;
    const scale = win.offsetWidth / win.getBoundingClientRect().width;
    handle.setPointerCapture(e.pointerId);
    handle.onpointermove = ev => {
      win.style.setProperty(prop, width + (ev.clientX - start) * scale * (left ? 1 : -1) + "px");
    };
    handle.onlostpointercapture = ev => {
      handle.onpointermove = handle.onlostpointercapture = null;
      const next = panel.offsetWidth;
      win.style.removeProperty(prop);
      if (ev.type === "lostpointercapture" && next !== width) save(next);
    };
  }} />;
}
