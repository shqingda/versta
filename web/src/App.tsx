import { useEffect, useState } from "react";
import { PanelLeft, SquarePen } from "lucide-react";
import { messages as t } from "./locales";
import { Versta } from "./mygo";
import { useView } from "./hooks";
import { act } from "./actions";
import { Sidebar } from "./components/Sidebar";
import { Transcript } from "./components/Transcript";
import { Dock } from "./components/Dock";

/**
 * App is the window: the sidebar, and the open session (or the page that
 * starts one) beside it. All it decides itself is what only changes the
 * look: whether the sidebar shows.
 */
export function App() {
  const [sidebar, setSidebar] = useState(true);
  const toggle = () => setSidebar((v) => !v);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (!e.metaKey || e.altKey || e.ctrlKey) return;
      if (e.key === "b") {
        e.preventDefault();
        toggle();
      } else if (e.key === "n") {
        e.preventDefault();
        act(Versta.newSession(""));
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <div className={`win ${sidebar ? "" : "nosb"}`}>
      <Sidebar open={sidebar} onToggle={toggle} />
      <section className="main">
        <Session sidebar={sidebar} onToggle={toggle} />
      </section>
    </div>
  );
}

function Session({ sidebar, onToggle }: { sidebar: boolean; onToggle: () => void }) {
  const app = useView((s) => s.app);
  const current = useView((s) => s.current);
  const empty = useView((s) => s.items.order.length === 0);

  if (app && !app.cwd && !current) {
    return (
      <>
        <Toolbar sidebar={sidebar} onToggle={onToggle} title={t.newSession()} />
        <div className="empty">
          <h3>{t.pickProject()}</h3>
          <p>{t.pickProjectBody()}</p>
          <button className="cbtn pri" onClick={() => act(Versta.chooseFolder())}>
            {t.chooseFolder()}
          </button>
        </div>
        <Dock tall />
      </>
    );
  }
  if (!current || empty) {
    return (
      <>
        <Toolbar sidebar={sidebar} onToggle={onToggle} title={current?.title ?? t.newSession()} />
        <div className="nhero">
          <h3>{t.askInProject(current?.project ?? app?.project ?? "")}</h3>
          {current?.subtitle && current.subtitle !== current.project && <div className="sub">{current.subtitle}</div>}
        </div>
        <Dock tall />
      </>
    );
  }
  return (
    <>
      <Transcript />
      <div className="edge" />
      <Toolbar sidebar={sidebar} onToggle={onToggle} title={current.title} />
      <Dock />
    </>
  );
}

function Toolbar({ sidebar, onToggle, title }: { sidebar: boolean; onToggle: () => void; title: string }) {
  const app = useView((s) => s.app);
  const current = useView((s) => s.current);
  const running = current?.state === "running";
  const changes = current?.changes;
  return (
    <div className="tb">
      {!sidebar && (
        <span className="gcap lg">
          <button title={t.showSidebar() + " ⌘B"} onClick={onToggle}>
            <PanelLeft />
          </button>
          <button title={t.newSession() + " ⌘N"} onClick={() => act(Versta.newSession(""))}>
            <SquarePen />
          </button>
        </span>
      )}
      <div className="tt">
        <b className="ell">{title}</b>
        {current && (
          <span>
            {running ? (
              <>
                <span className="spin" />
                {t.runningNow()}
              </>
            ) : (
              current.subtitle
            )}
          </span>
        )}
      </div>
      <span className="grow" />
      {app?.error && <span className="err ell" title={app.error}>{app.error}</span>}
      {app && app.connection !== "ready" && (
        <span className="conn">
          {app.connection === "disconnected" ? t.disconnectedNote() : <span className="spin" />}
        </span>
      )}
      {changes && (
        <span className="gcap lg" title={t.showChanges()}>
          <span>
            <b className="add" style={{ fontWeight: 600 }}>+{changes.added}</b>
            <b className="del" style={{ fontWeight: 600 }}>−{changes.removed}</b>
          </span>
        </span>
      )}
    </div>
  );
}
