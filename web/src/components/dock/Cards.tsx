import { composing } from "../../keys";
import { ArrowUp, Check, ChevronDown, ListChecks, Pencil, Play, X } from "lucide-react";
import { useRef, useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Button, IconButton, usePresence, useLeaving } from "@versta/ui";
import { type TaskView, Versta } from "../../mygo";
import { Reply } from "../LazyReply";

/** 顺便问一句（/btw）的问题和回答，关掉就没了，不进会话记录。 */
export function SideCard() {
  const side = useView((s) => s.composer?.side);
  const card = usePresence(side);
  if (!card.shown) return null;
  const { question, answer, err } = card.shown;
  return (
    <div ref={card.ref} className={`m-fold card-slot ${card.hidden ? "shut" : ""}`} inert={card.hidden}>
    <div><div className="ask side lg m-card" role="region" aria-label={t.sideAsk()}>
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

/** 计划的步骤、检查结果和批准按钮。等待批准时默认展开。 */
export function TaskCard({ task }: { task: TaskView }) {
  const [open, setOpen] = useState(task.action === "approve");
  const run = (action: string) => act(Versta.actOnPlan(task.id, action));
  return (
    <section className="ask side lg task-card" aria-label={t.plan()}>
      <button className="q" aria-expanded={open} onClick={() => setOpen(!open)}>
        <ListChecks />
        <span className="ell grow" title={task.title}>{task.title}</span>
        <span className="l2">{task.status}</span>
        <ChevronDown className="l2" />
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open}><div>
        <div className="said">
          {task.rows.map((r, i) => (
            <div className="task-row" key={i}>
              <div className="task-step">
                <span className="grow">{r.text}</span>
                <span className={"l2 " + r.state}>{r.status}</span>
              </div>
              {r.note && <p className="l2">{r.note}</p>}
              {r.evidence?.map((line, j) => <p className="l2" key={j}>{line}</p>)}
            </div>
          ))}
          <div className="task-checks">{task.checks}</div>
          {task.note && <p className="l2">{task.note}</p>}
        </div>
        {task.action && <div className="foot">
          <span className="grow">{task.action !== "approve" && t.taskVerify()}</span>
          <Button primary={task.action === "approve"} disabled={task.pending} onClick={() => run(task.action!)}>{task.label}</Button>
          {task.accept && <Button primary disabled={task.pending} onClick={() => run("accept")}>{t.taskAccept()}</Button>}
        </div>}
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
