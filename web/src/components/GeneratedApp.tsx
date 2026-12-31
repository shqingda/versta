import { useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Button } from "@versta/ui";
import { useView } from "../hooks";
import { useComposerActions } from "../composerActions";
import { bi } from "../prefs";
import { messages as t } from "../locales";
import { Versta, type PanelProject } from "../mygo";
import type { AppProps } from "../loomkit/PanelView";
import { PanelIdentity, PanelSelections } from "../loomkit/selectionContext";
import { AppNodes } from "../loomkit/AppNodes";
import { readFrame, type AppEvent } from "../loomkit/appTree";
import { enqueue, previous, remember } from "../loomkit/appSession";
import "../loomkit/app.css";

export function GeneratedApp(props: AppProps) {
  const session = useView(s => s.current?.id) ?? "";
  const identity = useContext(PanelIdentity) ?? "";
  return <SessionApp {...props} key={session + ":" + identity} identity={identity} session={session} />;
}

type HostAction = "load" | "changes" | "test" | "draft";

function SessionApp({ app, vars, draw, session, identity }: AppProps & { session: string; identity: string }) {
  const owner = useContext(PanelSelections);
  const composer = useComposerActions(session);
  const source = app.source;
  const [frame, setFrame] = useState(() => source ? previous(owner, identity, source) : undefined);
  const [active, setActive] = useState(false);
  const [queue, setQueue] = useState<AppEvent[]>([]);
  const [failed, setFailed] = useState(false);
  const [problem, setProblem] = useState("");
  const [added, setAdded] = useState("");
  const [project, setProject] = useState<PanelProject>();
  const [waiting, setWaiting] = useState<HostAction>();
  const request = useRef(0);
  const locked = useRef(false);
  const input = JSON.stringify(vars);
  const lastInput = useRef(input);
  const event = queue[0];
  const busy = !!event && !failed || !!waiting;
  const branch = project && (project.branch || project.head.slice(0, 8) || "HEAD");
  const summary = project && (!source || failed);
  const draft = summary ? `${branch}  ${t.changedFiles(project.files)}  +${project.added} −${project.removed}` : frame?.draft;
  useLayoutEffect(() => () => { request.current++; }, []);
  // Give feedback for a click, but allow the same result to be added again
  // if the user clears or undoes the edit in the composer.
  useEffect(() => {
    if (!added) return;
    const timer = setTimeout(() => setAdded(""), 1600);
    return () => clearTimeout(timer);
  }, [added]);
  useLayoutEffect(() => {
    if (input === lastInput.current) return;
    lastInput.current = input;
    if (active && source) setQueue(q => enqueue(q, { type: "inputs" }));
  }, [active, input, source]);

  // Process interactions in order. Only a validated frame commits its state.
  // Cancellation prevents a late render from an old reply or a superseded drag.
  useLayoutEffect(() => {
    if (!source || !event || failed || !active) return;
    const snapshot = project ? {
      head: project.head, branch: project.branch, files: project.files, added: project.added,
      removed: project.removed, test: project.test, done: project.done, total: project.total,
    } : null;
    // Just viewing a reply should not load the embedded interpreter. A reset
    // or session switch can happen while the chunk is still loading.
    let disposed = false;
    let cancel: (() => void) | undefined;
    const run = () => import("../loomkit/appVm").then(({ runApp }) => {
      if (disposed) return;
      cancel = runApp(source, {
        state: frame?.state ?? {}, event, inputs: JSON.parse(input), project: snapshot,
      }, raw => {
        const next = readFrame(raw);
        if (!next) { setFailed(true); return; }
        remember(owner, identity, source, next);
        setFrame(next);
        setQueue(q => q[0] === event ? q.slice(1) : q);
      });
    }).catch(() => { if (!disposed) setFailed(true); });
    const continuous = event.type === "inputs" || event.type === "change" && typeof event.value !== "boolean";
    const timer = continuous ? setTimeout(run, 35) : undefined;
    if (!continuous) void run();
    return () => { disposed = true; clearTimeout(timer); cancel?.(); };
  }, [event, failed, active, input, project, frame, identity, owner, source]);

  function emit(e: AppEvent) {
    if (locked.current || !active || failed) return;
    setQueue(q => enqueue(q, e));
  }
  function reset() {
    request.current++;
    locked.current = false;
    setWaiting(undefined);
    setQueue([]);
    setProject(undefined);
    setProblem("");
    setActive(false);
    setFailed(false);
    setFrame(undefined);
    setAdded("");
    if (source) remember(owner, identity, source, undefined);
  }
  function start() {
    setActive(true);
    setFailed(false);
    setProblem("");
    if (source) setQueue([{ type: frame ? "refresh" : "init" }]);
  }
  // The generated view can only emit local events. These host controls, their
  // labels, destinations, version and user confirmation all belong to Versta.
  async function host(action: HostAction) {
    if (locked.current || busy || !session || !identity) return;
    const seq = ++request.current;
    locked.current = true;
    setWaiting(action);
    setProblem("");
    try {
      if (action === "load") {
        const next = await Versta.readPanelProject(session, identity);
        if (seq !== request.current) return;
        setProject(next);
        start();
      } else if (action === "draft") {
        if (!draft || draft === added) return;
        await Versta.checkPanelDraft(session, identity, project?.version ?? "");
        if (seq !== request.current) return;
        const target = composer();
        if (!target) throw Error();
        target.appendSelection(draft);
        setAdded(draft);
      } else if (project) {
        await Versta.openPanelProject(session, identity, project.version, action);
      }
    } catch {
      if (seq !== request.current) return;
      if (app.project) {
        setProject(undefined);
        setActive(false);
        setFailed(false);
        setQueue([]);
      }
      setProblem(action === "load" ? bi("无法读取项目，请在当前项目的最新回答中重试", "Open the latest reply in a Git project and try again") :
        bi("回答或工作区已变化，请重新核对", "The reply or workspace changed. Review it again."));
    } finally {
      if (seq === request.current) {
        locked.current = false;
        setWaiting(undefined);
      }
    }
  }
  const launch = () => app.project ? void host("load") : start();
  const launchText = !source ? bi("读取项目摘要", "Read project summary") :
    app.project ? bi("读取项目摘要并运行", "Read project summary and run") :
    frame ? bi("恢复交互", "Resume interaction") : bi("运行交互工具", "Run interactive tool");
  const ready = active && !failed && (!app.project || !!project);
  const addDraft = draft && identity && <Button small disabled={busy || added === draft} onClick={() => void host("draft")}>
    {added === draft ? bi("已加入草稿", "Added to draft") : bi("加入草稿", "Add to draft")}
  </Button>;
  return <div className="loom-app" aria-busy={busy}>
    {project && <div className="loom-app-summary">
      <bdi className="ell" title={branch}>{branch}</bdi>
      <span>{t.changedFiles(project.files)}</span>
      <span className="tnum"><span className="add">+{project.added}</span> <span className="del">−{project.removed}</span></span>
      <Button small disabled={busy} onClick={launch}>{bi("刷新摘要", "Refresh summary")}</Button>
    </div>}
    {frame && <div className="loom-app-content" inert={!ready || !!waiting}>
      <AppNodes nodes={frame.view} draw={draw} emit={emit} pending={queue} />
    </div>}
    {failed && <div className="loom-app-actions">
      <span role="alert">{bi("工具未能完成本次计算", "The tool could not finish this calculation")}</span>
      <Button small disabled={busy} onClick={() => setFailed(false)}>{bi("重试", "Retry")}</Button>
    </div>}
    {problem && <div role="alert" className="l2">{problem}</div>}
    {ready && !summary && addDraft && <div className="loom-app-draft">
      <div className="sel" dir="auto">{draft}</div>
      {addDraft}
    </div>}
    <div className="loom-app-actions">
      {!ready && !failed && <Button small disabled={busy || !!app.project && !identity} onClick={launch}>{launchText}</Button>}
      {project && <>
        <Button small disabled={busy} onClick={() => void host("changes")}>{bi("审查改动", "Review changes")}</Button>
        {project.head && <Button small disabled={busy} onClick={() => void host("test")}>{bi("查看提交测试", "Open revision check")}</Button>}
        {summary && addDraft}
      </>}
      {busy && !frame && !project && <span role="status">{bi("正在运行…", "Running…")}</span>}
      {(active || frame || busy) && <button type="button" className="link l2" onClick={reset}>
        {busy && !failed && !frame ? bi("取消", "Cancel") : bi("重置", "Reset")}
      </button>}
    </div>
  </div>;
}
