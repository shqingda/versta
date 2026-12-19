import { flushSync } from "react-dom";
import { isMyGo } from "mygo-runtime";
import { useControl } from "./hooks";
import { Button, ToolButton, ToolGroup } from "@versta/ui";
import { type CSSProperties, useEffectEvent, useEffect, useState } from "react";
import { ListTree, Pencil, SquarePen } from "lucide-react";
import { PanelLeft, PanelRight } from "./components/Icons";
import { messages as t } from "./locales";
import { bi } from "./prefs";
import { events, Versta } from "./mygo";
import { useView } from "./hooks";
import { act } from "./actions";
import { composing } from "./keys";
import { Sidebar } from "./components/Sidebar";
import { Dock } from "./components/dock/Dock";
import { SessionMenu } from "./components/SessionMenu";
import { shortcutFor, dispatchShortcut } from "./shortcuts";
import { Find } from "./components/Find";
import { Transcript } from "./components/transcript/Transcript";
import { part } from "./part";
import { Bone, TranscriptBones } from "./components/Bones";

const Rewind = part(() => import("./components/Rewind").then((m) => m.Rewind));
const AddAccount = part(() => import("./components/AddAccount").then((m) => m.AddAccount));
const Inspector = part(() => import("./components/inspector/Inspector").then((m) => m.Inspector));
const Automations = part(() => import("./components/Automations").then((m) => m.Automations));
const Palette = part(() => import("./components/Palette").then((m) => m.Palette));

/** Stays true once flag has been true, so lazy panels keep exit animations. */
function useEver(flag: boolean | undefined): boolean {
  const [seen, setSeen] = useState(!!flag);
  if (flag && !seen) setSeen(true);
  return seen;
}

// Settings travel back through a view patch independently of the RPC.
// Keep the released width until that patch arrives, even across another drag.
function usePanelWidth(key: "sidebarWidth" | "inspectorWidth") {
  const saved = useView(s => s.app[key]) ?? 0;
  const [pending, setPending] = useState<{ width: number }>();
  useEffect(() => {
    if (pending?.width === saved) setPending(undefined);
  }, [pending, saved]);

  function save(width: number) {
    const request = { width };
    setPending(request);
    act(Versta.updateSettings({ [key]: width }).catch(error => {
      setPending(current => current === request ? undefined : current);
      throw error;
    }));
  }
  return [pending?.width ?? saved, save] as const;
}

/**
 * App is the window: the sidebar, and the open session (or the page that
 * starts one) beside it. All it decides itself is what only changes the
 * look: whether the sidebar shows.
 */
export function App() {
  const [visible, setSidebar] = useState(true);
  const [left, saveLeft] = usePanelWidth("sidebarWidth");
  const [right, saveRight] = usePanelWidth("inspectorWidth");
  const full = useView(s => s.inspector?.maximized);
  const [narrow, setNarrow] = useState(false);
  useEffect(() => {
    const el = document.querySelector<HTMLElement>(".win")!;
    const css = getComputedStyle(el);
    const min = (name: string) => parseFloat(css.getPropertyValue("--size-" + name));
    const threshold = min("sidebarMin") + min("sessionMin") + min("inspectorMin") + 2 * min("inset");
    const observer = new ResizeObserver(([entry]) => {
      setNarrow(entry!.contentRect.width < threshold);
    });
    observer.observe(el);
    let timer: number | undefined;
    const onResize = () => {
      document.documentElement.dataset.resizing = "true";
      window.clearTimeout(timer);
      timer = window.setTimeout(() => { delete document.documentElement.dataset.resizing; }, 180);
    };
    window.addEventListener("resize", onResize, { passive: true });
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", onResize);
      window.clearTimeout(timer);
    };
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
      for (const p of [Palette, Inspector, Automations]) void p.load().catch(() => {});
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
      {sidebar && !full && <Divider side="left" save={saveLeft} />}
      {inspector && !full && <Divider side="right" save={saveRight} />}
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
      <div className="empty-stage">
        <Toolbar onLogin={onLogin} title={t.newSession()} />
        <div className="nhero">
          <h3>{bi("有什么我可以帮你的？", "What can I help you with?")}</h3>
          <div className="empty-actions">
            <Button small onClick={() => act(Versta.chooseFolder())}>
              {t.chooseFolder()}
            </Button>
            <Button small primary onClick={() => act(Versta.newSession(""))}>
              {bi("直接开始对话", "Start without project")}
            </Button>
          </div>
        </div>
        <Dock />
      </div>
    );
  }
  // Until the session's log is read, nothing says whether it has messages.
  const loading = empty && !current?.start && (!app || app.connection === "starting" || app.connection === "syncing");
  const centered = !loading && (!current || empty);
  return (
    <div className={centered ? "empty-stage" : "session-stage"}>
      {loading ? (
        <TranscriptBones />
      ) : centered ? (
        <div className="nhero">
          <h3>{current?.project ? t.askInProject(current.project) : bi("有什么我可以帮你的？", "What can I help you with?")}</h3>
        </div>
      ) : (
        <>
          <Transcript />
          <div className="edge" />
        </>
      )}
      <Toolbar onLogin={onLogin} title={current?.title ?? (loading ? "" : t.newSession())} />
      <Dock />
    </div>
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

function Divider({ side, save }: { side: "left" | "right"; save: (width: number) => void }) {
  const left = side === "left";
  const prop = left ? "--left-preview" : "--right-preview";
  return <div className={`divider ${side}`} onDoubleClick={() => save(0)} onPointerDown={e => {
    if (e.button !== 0 || !e.isPrimary) return;
    e.preventDefault();
    const handle = e.currentTarget;
    const win = handle.parentElement!;
    const root = document.documentElement;
    const panel = win.querySelector<HTMLElement>(left ? ".sb" : ".insp");
    if (!panel || root.dataset.dragging) return;
    const css = getComputedStyle(win);
    const px = (name: string) => parseFloat(css.getPropertyValue(name)) || 0;
    const winW = win.offsetWidth;
    const sbGap = px("--sb-gap");
    const minW = left ? px("--size-sidebarMin") : px("--size-inspectorMin");
    const sessionMin = px("--size-sessionMin");
    const sbCur = win.classList.contains("nosb") ? 0 : (win.querySelector<HTMLElement>(".sb")?.offsetWidth ?? 0) + 2 * sbGap;
    const inspOpen = !!win.querySelector(".main.with-insp");
    const maxW = left
      ? Math.min(px("--size-sidebarMax"), inspOpen ? winW - sessionMin - px("--size-inspectorMin") - 2 * sbGap : winW - sessionMin - 2 * sbGap)
      : Math.min(2000, winW - sbCur - sessionMin);
    const startX = e.clientX;
    const startWidth = panel.offsetWidth;
    const scale = winW / win.getBoundingClientRect().width;
    let latest = startWidth;
    const id = e.pointerId;
    handle.setPointerCapture(id);
    root.dataset.dragging = side;

    const onMove = (ev: PointerEvent) => {
      if (ev.pointerId !== id) return;
      const raw = startWidth + (ev.clientX - startX) * scale * (left ? 1 : -1);
      const width = Math.round(Math.max(minW, Math.min(maxW, raw)));
      if (width === latest) return;
      latest = width;
      win.style.setProperty(prop, width + "px");
    };
    const onEnd = (ev: PointerEvent) => {
      if (ev.pointerId !== id) return;
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onEnd);
      window.removeEventListener("pointercancel", onEnd);
      handle.removeEventListener("lostpointercapture", onEnd);
      if (ev.type === "pointerup") {
        onMove(ev);
        // Commit the preference before removing the drag override.
        if (latest !== startWidth) flushSync(() => save(latest));
      }
      win.style.removeProperty(prop);
      delete root.dataset.dragging;
    };
    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onEnd);
    window.addEventListener("pointercancel", onEnd);
    handle.addEventListener("lostpointercapture", onEnd);
  }} />;
}
