import { composing } from "../../keys";
import { ArrowUp, Check, ChevronDown, ListChecks, Pencil, Play, X } from "lucide-react";
import { useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Button, IconButton, usePresence, useLeaving } from "@versta/ui";
import { type TaskView, Versta } from "../../mygo";
import { Reply } from "../LazyReply";
import { Ring, State, type Mark } from "../State";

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

const MARKS: Record<string, Mark> = {
  completed: "done", in_progress: "run", paused: "pause", blocked: "fail", failed: "fail", skipped: "skip", cancelled: "skip",
};

/** 计划就是一份清单：批准后逐条完成，做完就结束。收起时显示正在做的一步，展开时显示整份清单。 */
export function TaskCard({ task }: { task: TaskView }) {
  const [open, setOpen] = useState(!!task.open);
  const list = useRef<HTMLDivElement>(null);
  const [at, setAt] = useState({ top: 0, height: 0 });
  const now = task.rows[task.now];
  useLayoutEffect(() => setOpen(!!task.open), [task.open]); // 批准以后全文在对话里
  useLayoutEffect(() => {
    const row = list.current?.children[task.now + 1] as HTMLElement | undefined;
    const box = list.current?.parentElement;
    if (!row || !box || task.now < 0) return;
    setAt({ top: row.offsetTop, height: row.offsetHeight });
    if (open) box.scrollTop = row.offsetTop - (box.clientHeight - row.offsetHeight) / 2;
  }, [open, task.now, now?.text]);
  return (
    <section className={`ask side task-card ${task.review ? "review" : ""}`} aria-label={t.plan()}>
      <div className="task-head">
        <button className="q" aria-expanded={open} onClick={() => setOpen(!open)}>
          {task.review ? <ListChecks /> : <Ring part={task.done / task.rows.length} paused={task.paused} />}
          <span className="ell grow" title={!open && now ? now.text : task.title}>
            {!open && now ? <>{task.paused && <span className="l2">{t.planStoppedAt()} </span>}{now.text}</> : task.title}
          </span>
          {!task.review && <span className="l2 task-status tnum" role="status">{task.done}/{task.rows.length}</span>}
          <ChevronDown className="l2" />
        </button>
        {task.action && (
          <Button small primary={task.action !== "pause"} disabled={task.pending}
            onClick={() => act(Versta.actOnPlan(task.id, task.action!))}>
            {task.label}
          </Button>
        )}
      </div>
      {task.summary && <div className="task-summary ell" title={task.summary}>{task.summary}</div>}
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open}><div>
        <div className="said">
          <div className="plan-rows" ref={list}>
            <i className="plan-now" style={{ translate: `0 ${at.top}px`, height: at.height, opacity: now ? 1 : 0 }} />
            {task.rows.map((r, i) => (
              <div className={`plan-row ${r.state}`} key={i} aria-current={i === task.now ? "step" : undefined}>
                {task.review ? <span className="n">{i + 1}</span> : <State mark={MARKS[r.state] ?? "wait"} label={r.status} />}
                <span className="grow">{r.text}{r.note && <span className="l2">{r.note}</span>}</span>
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
export function Queue() {
  const composer = useView((s) => s.composer);
  const queued = composer?.queued;
  const [editing, setEditing] = useState("");
  const list = useRef<HTMLDivElement>(null);
  const rows = useLeaving(queued ?? [], list, true);
  if (!rows.length) return null;
  return (
    <div className="queue" ref={list}>
      {composer?.resumeQueue && (
        <Button onClick={() => act(Versta.resumeQueue(composer.draftFor ?? ""))}>
          <Play size={13} /> {t.resumeQueue()}
        </Button>
      )}
      {rows.map(({ row: q, leaving }) => (
        <div key={q.id} className={`m-fold ${leaving ? "shut" : ""}`} inert={leaving}><div>
        <div className="qi m-in">
          {editing === q.id && q.editable ? (
            <form className="queue-edit grow" onSubmit={(e) => {
              e.preventDefault();
              act(Versta.changeQueued(q.id, String(new FormData(e.currentTarget).get("message"))).then(() => setEditing("")));
            }}>
              <textarea autoFocus className="grow" rows={1} aria-label={t.edit()} name="message" defaultValue={q.original}
                onKeyDown={(e) => { if (e.key === "Escape" && !composing(e.nativeEvent)) { e.stopPropagation(); setEditing(""); } }} />
              <IconButton title={t.save()} type="submit"><Check /></IconButton>
              <IconButton title={t.cancel()} type="button" onClick={() => setEditing("")}><X /></IconButton>
            </form>
          ) : (
            <>
              <span className="grow ell">{q.text}</span>
              {q.editable && <IconButton title={t.edit()} onClick={() => setEditing(q.id)}><Pencil /></IconButton>}
              {q.sendable && (
                <IconButton title={t.send()} onClick={() => act(Versta.sendNow(q.id))}>
                  <ArrowUp />
                </IconButton>
              )}
              <IconButton title={t.delete()} onClick={() => act(Versta.unqueue(q.id))}>
                <X />
              </IconButton>
            </>
          )}
        </div>
        </div></div>
      ))}
    </div>
  );
}
