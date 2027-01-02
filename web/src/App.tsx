import { isMyGo } from "mygo-runtime";
import { ComposerTarget, type ComposerActions } from "./composerActions";
import { Button } from "@versta/ui";
import { type CSSProperties, useRef, useEffect, useState } from "react";
import { messages as t } from "./locales";
import { bi } from "./prefs";
import { Versta } from "./mygo";
import { useControl, useView } from "./hooks";
import { act } from "./actions";
import { Sidebar } from "./components/Sidebar";
import { Dock } from "./components/dock/Dock";
import { Transcript } from "./components/transcript/Transcript";
import { part } from "./part";
import { TranscriptBones } from "./components/Bones";
import { usePanelWidth } from "./app/usePanelWidth";
import { usePendingValue } from "./app/usePendingValue";
import { useNarrow } from "./app/useNarrow";
import { hasOverview, Overview } from "./components/Overview";
import { WorkRail } from "./components/WorkRail";
import { useWindowLayout } from "./app/useWindowLayout";
import { useWindowShortcuts } from "./app/useWindowShortcuts";
import { WindowTools } from "./app/WindowTools";
import { SessionToolbar } from "./app/SessionToolbar";
import { PanelDivider } from "./app/PanelDivider";
import { GlobalOverlays, preloadOverlays } from "./app/GlobalOverlays";

const Automations = part(() => import("./components/Automations").then((m) => m.Automations), TranscriptBones);
/**
 * App is the window: the sidebar, and the open session (or the page that
 * starts one) shown it. All it decides itself is what only changes the
 * look: whether the sidebar shows.
 */
export function App() {
  const [visible, setSidebar] = useState(true);
  const [left, saveLeft] = usePanelWidth("sidebarWidth");
  const [right, saveRight] = usePanelWidth("inspectorWidth");
  const full = useView(s => s.inspector?.maximized);
  const narrow = useWindowLayout();
  const login = useView((s) => s.app.loginEntry);
  const [adding, setAdding] = useState(false);
  useEffect(() => { if (!login) setAdding(false); }, [login]);
  useEffect(() => {
    if (!isMyGo()) return;
    const refresh = () => {
      act(Versta.refreshTestStatus());
      act(Versta.quotaFocused());
    };
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, []);
  useControl("add-account", () => setAdding(true));
  // Once the window shows, get what a click or a key opens next.
  useEffect(() => {
    const id = setTimeout(() => {
      preloadOverlays();
      void Automations.load().catch(() => {});
    }, 100);
    return () => clearTimeout(id);
  }, []);
  const inspector = useView((s) => !!s.inspector);
  const page = useView((s) => s.app?.page ?? "");
  const fullFiles = useView(s => s.inspector?.maximized && s.inspector.tab === "files");
  const folded = useView(s => s.inspector?.folded);
  const sidebar = visible && (full || !(inspector && narrow));
  const toggle = () => {
    if (full) return setSidebar(v => !v);
    if (narrow && inspector) act(Versta.showInspector(false, ""));
    setSidebar(!sidebar);
  };
  const composer = useRef<ComposerActions | null>(null);
  useWindowShortcuts(toggle);

  return (
    <ComposerTarget.Provider value={composer}>
    <div className={`win ${sidebar ? "" : "nosb"} ${fullFiles ? "expanded-files" : full ? "maximized" : ""} ${folded ? "folded" : ""}`}
      style={{ "--left-pref": left ? left + "px" : undefined, "--right-pref": right ? right + "px" : undefined } as CSSProperties}>
      {sidebar && !full && <PanelDivider side="left" save={saveLeft} shut={toggle} />}
      {inspector && !full && <PanelDivider side="right" save={saveRight} />}
      <Sidebar open={sidebar} onToggle={toggle} />
      <WindowTools shown={!sidebar} onToggle={toggle} />
      <section className={`main ${inspector ? "with-insp" : ""}`}>
        {page === "automations" ? (
          <Automations />
        ) : (
          <Session />
        )}
      </section>
      <GlobalOverlays adding={adding} close={() => setAdding(false)} />
    </div>
    </ComposerTarget.Provider>
  );
}

function Session() {
  const app = useView((s) => s.app);
  const current = useView((s) => s.current);
  const empty = useView((s) => s.items.order.length === 0);

  const [overview, commitOverview] = usePendingValue(!!app?.overview);
  const toggleOverview = () => commitOverview(!overview, () => Versta.updateSettings({ overview: !overview }));
  const [stage, narrow, roomy] = useNarrow();
  const listed = !!useView(hasOverview);
  const shown = overview && listed;
  const inspector = useView((s) => !!s.inspector);
  // The plan at work goes beside the conversation where there is room, and
  // stays there or over the composer as last chosen.
  const planned = useView((s) => !!s.composer?.task && !s.composer.task.review);
  const [railShut, shutRail] = useState(false);
  const [slot, setSlot] = useState<HTMLDivElement | null>(null);
  const previous = useRef<string | undefined>(undefined);
  const fresh = empty && !!current?.start;
  useEffect(() => { previous.current = fresh ? current?.id : undefined; }, [fresh, current?.id]);
  if (app && !app.cwd && !current && app.connection === "ready") {
    return (
      <div className="empty-stage">
        <SessionToolbar title={t.newSession()} />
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
        <Dock centered />
      </div>
    );
  }
  // Until the session's log is read, nothing says whether it has messages.
  const loading = empty && !current?.start && (!app || app.connection === "starting" || app.connection === "syncing");
  const centered = !loading && (!current || empty);
  const besides = roomy && !!planned && !inspector && !centered && !loading;
  const rail = besides && !railShut;
  return (
    <div ref={stage} className={`${centered ? "empty-stage" : "session-stage"} ${rail ? "with-rail" : narrow ? "over-overview" : shown ? "with-overview" : ""}`}>
      {loading ? (
        <TranscriptBones />
      ) : centered ? (
        <div className="nhero">
          <h3>{current?.project ? t.askInProject(current.project) : bi("有什么我可以帮你的？", "What can I help you with?")}</h3>
        </div>
      ) : (
        <Transcript firstSend={!!current && previous.current === current.id} />
      )}
      {(!centered || shown || inspector) && <div className="edge" /> /* a new session alone has nothing to part */}
      <SessionToolbar title={current?.title ?? (loading ? "" : t.newSession())} overview={shown} onOverview={listed ? toggleOverview : undefined} />
      <Dock centered={centered} rail={rail ? slot : null} onRail={besides ? () => shutRail(rail) : undefined} />
      <WorkRail open={rail} overview={shown} slot={setSlot} />
      {listed && <Overview open={shown && !rail} />}
    </div>
  );
}
