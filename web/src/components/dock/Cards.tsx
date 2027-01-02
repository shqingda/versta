import { composing } from "../../keys";
import { ArrowUp, ChevronDown, ListChecks, Pencil, Play, X } from "lucide-react";
import { type CSSProperties, useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Button, IconButton, usePresence, useLeaving } from "@versta/ui";
import { type TaskView, Versta } from "../../mygo";
import { bi } from "../../prefs";
import { Reply } from "../LazyReply";
import { usePlanPosition } from "./usePlanPosition";
import { Clock, Ring, State, type Mark } from "../State";

/** 顺便问一句（/btw）的问题和回答，关掉就没了，不进会话记录。 */
export function SideCard() {
  const side = useView((s) => s.composer?.side);
  const card = usePresence(side);
  if (!card.shown) return null;
  const { question, answer, err } = card.shown;
  return (
    <div ref={card.ref} className={`m-fold card-slot ${card.hidden ? "shut" : ""}`} inert={card.hidden}>
    <div><div className="ask side raised m-card" role="region" aria-label={t.sideAsk()}>
      <div className="q">
        <span className="ell">{question}</span>
        <span className="l2">{t.sideAskBadge()}</span>
        <span className="grow" />
        <IconButton title={t.close()} onClick={() => act(Versta.dismissSide())}>
          <X />
        </IconButton>
      </div>
      <div className="said" aria-live="polite">
        {err ? <p className="bad">{err}</p> : answer ? <Reply text={answer} streaming={false} /> : <p className="l2">{t.sideThinking()}</p>}
      </div>
    </div></div></div>
  );
}

/** 上一轮怎么停下的，贴在输入框上沿。继续、停止或关掉后就收走，关掉的在对话里留一行。 */
export function RestBar() {
  const rest = useView((s) => s.composer?.rest);
  const session = useView((s) => s.current?.id) ?? "";
  const ready = useView((s) => !!s.composer?.canSend && !s.composer.busy);
  const bar = usePresence(rest);
  if (!bar.shown) return null;
  const { item, text, action } = bar.shown;
  return (
    <div ref={bar.ref} className={`m-fold card-slot ${bar.hidden ? "shut" : ""}`} inert={bar.hidden}>
      <div><div className="rest-bar" role="status">
        <State mark={action === "stop" ? "fail" : "pause"} />
        <span className="grow ell" title={text}>{text}</span>
        {action === "stop"
          ? <Button small disabled={!session} onClick={() => act(Versta.cancel(session))}>{t.stopAction()}</Button>
          : <Button small disabled={!ready || !session} onClick={() => act(Versta.continueTurn(session))}>{t.continueAction()}</Button>}
        <IconButton title={t.close()} onClick={() => act(Versta.dismissRest(session, item))}><X /></IconButton>
      </div></div>
    </div>
  );
}

const MARKS: Record<string, Mark> = {
  completed: "done", in_progress: "run", asking: "ask", paused: "pause", blocked: "fail", failed: "fail", skipped: "skip", cancelled: "skip", unreported: "ask",
};

/**
 * 计划就是一份清单：批准后逐条完成，做完就结束。收起时显示正在做的一步，展开时显示整份清单。
 * 有 onRail 时展开就是搬到右侧工作栏，rail 表示正在那里。
 */
export function TaskCard({ task, rail = false, onRail }: { task: TaskView; rail?: boolean; onRail?: () => void }) {
  const [listed, setOpen] = useState(!!task.open);
  const open = onRail ? rail : listed;
  const list = usePlanPosition(task, open, rail);
  const now = task.rows[task.now];
  const title = open ? task.title : now?.text || task.next || task.title;
  useLayoutEffect(() => setOpen(!!task.open), [task.open]);
  return (
    <section className={`ask side task-card ${task.review ? "review" : ""}`} aria-label={t.plan()}>
      <div className="task-head">
        <button className="q" aria-expanded={open} onClick={onRail ?? (() => setOpen(!open))}>
          {task.review ? <ListChecks /> : !rail && (now?.state === "asking"
            ? <State mark="ask" label={now.status} />
            : <Ring part={task.rows.length ? task.done / task.rows.length : 0} paused={task.paused} />)}
          <span className="ell grow" title={title}>
            {rail ? bi("执行计划", "Plan") : !open && now ? <>{task.paused && <span className="l2">{t.planStoppedAt()} </span>}{now.text}</> : title}
          </span>
          {!task.review && <span className="l2 task-status tnum" role="status" title={task.budget}>{task.done}/{task.rows.length}</span>}
          <ChevronDown className="l2" />
        </button>
        {task.action && (
          <Button small primary={task.action !== "pause"} disabled={task.pending}
            onClick={() => act(Versta.actOnPlan(task.id, task.action!))}>
            {task.label}
          </Button>
        )}
      </div>
      {!task.review && open && task.rows.length > 0 && <div className="plan-splits" style={{ "--steps": task.rows.length } as CSSProperties} aria-hidden="true">
        {task.rows.map((row, i) => <i key={i} className={row.state} />)}
      </div>}
      {rail && task.title && <div className="plan-title">{task.title}</div>}
      {task.summary && <div className="task-summary ell" role="status" title={task.summary}>{task.summary}</div>}
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open}><div>
        <div className="said">
          <div className="plan-rows" ref={list}>
            <i className="plan-now" hidden={!now} aria-hidden />
            {task.rows.map((r, i) => (
              <div className={`plan-row ${r.state}`} key={i} aria-current={i === task.now ? "step" : undefined} title={r.detail}>
                {task.review ? <span className="n">{i + 1}</span> : <State mark={MARKS[r.state] ?? "wait"} label={r.detail ? r.status + t.clauseSeparator() + r.detail : r.status} />}
                <span className="grow">{r.text}{r.note && <span className="l2">{r.note}</span>}</span>
                {r.since ? <Clock since={r.since} className="split-time tnum" /> : r.took && <span className="split-time tnum">{r.took}</span>}
              </div>
            ))}
          </div>
          {task.check && <div className="plan-check"><span className="l2">{t.planCheck()}</span><span>{task.check}</span></div>}
        </div>
      </div></div>
    </section>
  );
}

/** 排队等待发送的提问。 */
export function Queue({ rail = false }: { rail?: boolean }) {
  const composer = useView((s) => s.composer);
  const queued = composer?.queued;
  const [editing, setEditing] = useState<{ id: string; index: number }>();
  const restore = useRef<typeof editing>(undefined);
  const send = composer?.busy ? t.steerIt() : t.sendNow();
  const list = useRef<HTMLDivElement>(null);
  const rows = useLeaving(queued ?? [], list, true);
  useLayoutEffect(() => {
    if (editing && queued?.some(q => q.id === editing.id && q.editable)) {
      restore.current = editing;
      return;
    }
    const previous = restore.current;
    if (!previous) return;
    restore.current = undefined;
    if (editing) setEditing(undefined);
    const active = document.activeElement;
    if (active && active !== document.body && !active.closest(".queue-edit")) return;
    const items = list.current?.querySelectorAll<HTMLElement>(".m-fold:not([inert]) .qi");
    const index = queued?.findIndex(q => q.id === previous.id) ?? -1;
    const item = items?.[index >= 0 ? index : Math.min(previous.index, items.length - 1)];
    (item?.querySelector("button") ?? document.querySelector<HTMLTextAreaElement>(".composer textarea"))?.focus();
  }, [editing, queued]);
  if (!rows.length) return null;
  const positions = new Map(queued?.map((q, index) => [q.id, index]));
  return (<>
    {rail && <h3 className="queue-title">{bi("排队消息", "Queued")}<span>{queued?.length ?? 0}</span></h3>}
    <div className="queue" ref={list}>
      {composer?.resumeQueue && (
        <Button onClick={() => act(Versta.resumeQueue(composer.draftFor ?? ""))}>
          <Play size={13} /> {t.resumeQueue()}
        </Button>
      )}
      {rows.map(({ row: q, leaving }) => {
        const index = positions.get(q.id) ?? 0;
        const label = (action: string) => t.queueAction(action, String(index + 1));
        return (
          <div key={q.id} className={`m-fold ${leaving ? "shut" : ""}`} inert={leaving}><div>
          <div className="qi m-in">
            {editing?.id === q.id && q.editable ? (
              <form className="queue-edit grow" onSubmit={(e) => {
                e.preventDefault();
                act(Versta.changeQueued(q.id, String(new FormData(e.currentTarget).get("message"))).then(() => setEditing(current => current === editing ? undefined : current)));
              }}>
                <textarea autoFocus className="grow" rows={1} aria-label={label(t.edit())} name="message" defaultValue={q.original}
                  onKeyDown={(e) => {
                    if (composing(e.nativeEvent)) return;
                    if (e.key === "Escape") setEditing(undefined);
                    else if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) { e.preventDefault(); e.currentTarget.form?.requestSubmit(); }
                    else return;
                    e.stopPropagation();
                  }} />
                <Button small aria-label={label(t.cancel())} type="button" onClick={() => setEditing(undefined)}>{t.cancel()}</Button>
                <Button small primary aria-label={label(t.save())} type="submit">{t.save()}</Button>
              </form>
            ) : (
              <>
                <span className="grow ell">{q.text}</span>
                {q.editable && <IconButton title={t.edit()} aria-label={label(t.edit())} onClick={() => setEditing({ id: q.id, index })}><Pencil /></IconButton>}
                {q.sendable && (
                  <IconButton title={send} aria-label={label(send)} onClick={() => act(Versta.sendNow(q.id))}>
                    <ArrowUp />{rail && <span>{send}</span>}
                  </IconButton>
                )}
                <IconButton title={t.delete()} aria-label={label(t.delete())} onClick={() => act(Versta.unqueue(q.id))}>
                  <X />
                </IconButton>
              </>
            )}
          </div>
          </div></div>
        );
      })}
    </div>
  </>);
}
