import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { messages as t } from "../../locales";
import { type TaskNode } from "../../mygo";
import { redact } from "../../errors";
import { Reply } from "../LazyReply";
import { Clock, State, type Mark } from "../State";

/** 子任务列表。同时跑的和有先后的是同一种样子。 */
export function Subtasks({ tasks }: { tasks: TaskNode[] }) {
  const [open, setOpen] = useState(true);
  const done = tasks.filter((k) => k.state === "done").length, bad = tasks.filter((k) => k.state === "fail").length;
  return (
    <div className="m-in tasks">
      <button className={`disc ${open ? "" : "shut"}`} aria-expanded={open} onClick={() => setOpen(!open)}>
        <ChevronDown />
        <b>{t.subTasks(tasks.length)}</b>
        <span>
          {done > 0 && t.subTasksDone(done)}
          {done > 0 && bad > 0 && t.clauseSeparator()}
          {bad > 0 && <span className="bad">{t.subTasksFailed(bad)}</span>}
        </span>
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}><div>
        <div className="task-list">{tasks.map((k) => <Subtask key={k.id} task={k} />)}</div>
      </div></div>
    </div>
  );
}

function Subtask({ task }: { task: TaskNode }) {
  const [open, setOpen] = useState(false);
  const [mounted, setMounted] = useState(false);
  const mark = (task.state || "wait") as Mark;
  const steps = task.steps ?? [];
  const more = steps.length > 0 || !!task.output;
  const line = task.line ? redact(task.line) : mark === "run" ? steps.at(-1) : "";
  return (
    <div className={`task ${mark}`}>
      <button className="task-main" aria-expanded={more ? open : undefined} disabled={!more}
        onClick={() => { setMounted(true); setOpen(!open); }}>
        <State mark={mark} label={states[mark]?.()} />
        <span className="task-text">
          <span className="ell" title={task.description}>{task.description}</span>
          {line && (!open || mark !== "run") && <span className="ell task-now" title={line}>{line}</span>}
        </span>
        {task.since ? <Clock since={task.since} className="r tnum" /> : task.took ? <span className="r tnum">{task.took}</span> : null}
      </button>
      {more && <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}><div>
        {mounted && <div className="task-steps">
          {steps.map((s, i) => <span className="ell" key={i}>{s}</span>)}
          {task.output && <div className="task-answer"><Reply text={task.output} streaming={false} /></div>}
        </div>}
      </div></div>}
    </div>
  );
}

const states: Partial<Record<Mark, () => string>> = {
  run: () => t.running(),
  done: () => t.done(),
  fail: () => t.failed(),
  skip: () => t.skipped(),
  wait: () => t.taskPending(),
};
