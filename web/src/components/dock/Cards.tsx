import { composing } from "../../keys";
import { ArrowUp, Check, ChevronDown, ListChecks, Pencil, Play, X } from "lucide-react";
import { useLayoutEffect, useRef, useState } from "react";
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

const ALLOWED_PLAN_ACTIONS = new Set([
  "approve",
  "pause",
  "resume",
  "verify",
  "review",
  "accept",
  "rework",
  "stop",
]);

/** 这里只列进度。执行记录在会话中，收起列表也能继续执行。 */
export function TaskCard({ task }: { task: TaskView }) {
  const [open, setOpen] = useState(task.stage === "review_plan" || task.action === "approve");
  const [edited, setEdited] = useState<string>();
  const field = useRef<HTMLTextAreaElement>(null);
  const commands = edited ?? (task.commands ?? []).join("\n");
  const editing = !!task.editCommands && (!task.confirmed || edited !== undefined);
  const run = (action: string) => {
    if (action !== "approve" && action !== "verify")
      return act(Versta.actOnPlan(task.id, action, task.binding ?? "", task.reviewId ?? ""));
    // Commands run only once they were in sight.
    if (editing && !open && (action === "verify" || commands.trim())) return setOpen(true);
    if (action === "verify" && !commands.trim()) return field.current?.focus();
    act(Versta.confirmPlanCommands(task.id, action, commands).then(() => setEdited(undefined)));
  };
  const active = useRef<HTMLDivElement>(null);
  const current = task.rows.findIndex(r => r.state === "in_progress");
  useLayoutEffect(() => {
    const row = active.current;
    const list = row?.parentElement;
    if (open && row && list) list.scrollTop = row.offsetTop - (list.clientHeight - row.offsetHeight) / 2;
  }, [open, current]);

  // Strict fail-closed policy: never render waive/skip/force-accept buttons,
  // and never render accept while stage is blocked.
  const canRenderAction = (action?: string): action is string =>
    !!action &&
    ALLOWED_PLAN_ACTIONS.has(action) &&
    !(task.stage === "blocked" && action === "accept");

  const primaryAction = canRenderAction(task.action) ? task.action : undefined;
  const secondaryAction =
    canRenderAction(task.secondaryAction) && task.secondaryAction !== primaryAction
      ? task.secondaryAction
      : undefined;
  const pausedLabel = t.taskPaused();
  const showPausedPrefix = !!task.paused && !task.status.startsWith(pausedLabel);

  return (
    <section
      className={`ask side lg task-card ${task.stage ? `stage-${task.stage}` : ""}`}
      aria-label={t.plan()}
    >
      <div className="task-head">
        <button className="q" aria-expanded={open} onClick={() => setOpen(!open)}>
          <ListChecks />
          <span className="ell grow" title={task.title}>{task.title}</span>
          <span className={`l2 task-status ${task.tone ?? ""}`} role="status">
            {showPausedPrefix && <strong>{pausedLabel} · </strong>}
            {task.status}
          </span>
          <ChevronDown className="l2" />
        </button>
        {(secondaryAction || primaryAction) && (
          <div className="task-actions">
            {secondaryAction && task.secondaryLabel && (
              <Button small disabled={task.pending} onClick={() => run(secondaryAction)}>
                {task.secondaryLabel}
              </Button>
            )}
            {primaryAction && task.label && (
              <Button
                small
                primary={primaryAction !== "pause" && primaryAction !== "stop"}
                disabled={task.pending && primaryAction !== "stop"}
                onClick={() => run(primaryAction)}
              >
                {task.label}
              </Button>
            )}
          </div>
        )}
      </div>
      {task.summary && (
        <div className={`task-summary ell ${task.tone ?? ""}`} title={task.summary}>
          {task.summary}
        </div>
      )}
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open}><div>
        <div className="said">
          {task.rows.map((r, i) => (
            <div className="task-row" key={i} ref={current === i ? active : undefined}>
              <button className="task-step" disabled={!r.target} title={r.text}
                onClick={() => act(Versta.jumpToPlanStep(task.id, i + 1))}>
                <span className="l2">{i + 1}.</span>
                <span className="grow ell">{r.text}</span>
                <span className={"l2 " + r.state}>{r.status}</span>
              </button>
            </div>
          ))}
          {editing && (
            <div className="task-commands">
              <div className="task-section-head">{t.planCommands()}</div>
              <textarea ref={field} aria-label={t.planCommands()} rows={1} spellCheck={false} value={commands}
                onChange={(e) => setEdited(e.target.value)}
                onKeyDown={(e) => { if (e.key === "Escape" && !composing(e.nativeEvent)) { e.stopPropagation(); setEdited(undefined); } }} />
              {edited !== undefined && task.stage !== "review_plan" && primaryAction !== "verify" && secondaryAction !== "verify" && (
                <Button small disabled={task.pending || !commands.trim()} onClick={() => run("verify")}>{t.taskVerify()}</Button>
              )}
            </div>
          )}
          {(!!task.checks?.length || !!task.failures?.length) && (
            <div className="task-checks">
              <div className="task-section-head">
                <span className="grow">{t.planVerificationTitle()}</span>
                {task.editCommands && !editing && (
                  <IconButton title={t.planCommands()} onClick={() => setEdited(commands)}><Pencil /></IconButton>
                )}
              </div>
              {task.checks?.map((chk) => (
                <div className="task-row" key={chk.id}>
                  <button
                    className="task-step task-check"
                    disabled={!chk.target}
                    title={chk.reason ? `${chk.title} — ${chk.reason}` : chk.title}
                    onClick={() => chk.target && act(Versta.jumpToPlanItem(task.id, chk.target))}
                  >
                    <span className="grow ell">{chk.title}</span>
                    <span className={`l2 ${chk.state}`}>{chk.status}</span>
                  </button>
                </div>
              ))}
              {task.failures?.map((f) => (
                <div className="task-row task-failure" key={f.callId}>
                  <span className="grow ell bad" title={f.command}>{f.command}</span>
                  <Button small disabled={task.pending} onClick={() => act(Versta.expectPlanFailure(task.id, f.callId))}>
                    {t.taskExpectFailure()}
                  </Button>
                </div>
              ))}
            </div>
          )}
          {task.review && (
            <div className="task-review">
              <div className="task-section-head">{t.planReviewTitle()}</div>
              <div className="task-row">
                <button
                  className="task-step"
                  disabled={!task.review.target}
                  title={task.review.summary || task.review.status}
                  onClick={() => task.review?.target && act(Versta.jumpToPlanItem(task.id, task.review.target))}
                >
                  <span className="grow ell">{task.review.summary || t.planReviewTitle()}</span>
                  <span className={`l2 ${task.review.state}`}>{task.review.status}</span>
                </button>
              </div>
            </div>
          )}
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
