import { composing } from "../keys";
import { useControl } from "../hooks";
import { EffortSlider } from "./EffortSlider";
import { SheetPresence, Segmented, Button, Field, IconButton, Menu, MenuItem, Select, Sheet, Toggle, ToolButton, ToolGroup, usePresence } from "@versta/ui";
import { useEffect, useRef, useState } from "react";
import { CircleAlert, Ellipsis, Folder, Play, Plus } from "lucide-react";
import { messages as t } from "../locales";
import { AgentSelect } from "./AgentSelect";
import { Versta, type AgentOption, type AutomationForm, type AutomationRow, type Trigger } from "../mygo";
import { useDismiss, useView } from "../hooks";
import { act } from "../actions";
import { FormBones } from "./Bones";

/**
 * Automations is the scheduled tasks page, laid out as the Clock app's
 * alarms. Go words every line; the page holds only the open sheet's draft.
 */
export function Automations() {
  const page = useView((s) => s.autoPage);
  const rows = useView((s) => s.automations);
  const [form, setForm] = useState<AutomationForm | null>(null);
  const [deleting, setDeleting] = useState<AutomationRow | null>(null);
  const [filter, setFilter] = useState("all");
  const [detail, setDetail] = useState("");
  const edit = async (id: string) => setForm(await Versta.automationForm(id));
  useControl("schedule", () => { void edit(""); });
  // Signing in to an agent leaves the page; what was written comes back with it.
  useEffect(() => {
    if (setAside) setForm(setAside);
    setAside = null;
  }, []);
  if (!page) return null;
  const list = rows ? rows.order.map((id) => rows.byId[id]!).filter(Boolean) : [];
  const selected = list.find(r => r.id === detail);
  const visible = list.filter(r => filter === "all" || (filter === "paused" ? !r.enabled : r.bad));
  return (
    <>
      <div className="page">
        <div className="pcol">
          {page.loading ? (
            <FormBones />
          ) : list.length === 0 ? (
            <div className="empty" style={{ position: "static", marginTop: 80 }}>
              <h3>{t.automations()}</h3>
              <Button primary onClick={() => edit("")}>
                {t.newAutomation()}
              </Button>
            </div>
          ) : (
            <>
            <div className="task-filters">
              <Segmented value={filter} options={[
                { id: "all", name: t.taskAll() }, { id: "attention", name: t.taskAttention() },
                { id: "paused", name: t.taskPausedFilter() },
              ]} onChange={setFilter} />
            </div>
            {!visible.length && <div className="task-filters">{t.taskEmpty()}</div>}
            <div className="form">
              {visible.map((r) => (
                <Alarm key={r.id} row={r} onDetail={() => setDetail(r.id)} onEdit={() => edit(r.id)} onDelete={() => setDeleting(r)} />
              ))}
            </div>
            </>
          )}
        </div>
      </div>
      <div className="edge" />
      <div className="tb">
        <div className="tt">
          <b>{t.automations()}</b>
          <span>{page.subtitle}</span>
        </div>
        <div className="tb-end">
          <ToolGroup>
            <ToolButton title={t.newAutomation()} onClick={() => edit("")}>
              <Plus />
            </ToolButton>
          </ToolGroup>
        </div>
      </div>
      <SheetPresence>{selected && <TaskDetail key={selected.id} row={selected} close={() => setDetail("")}
        edit={() => { setDetail(""); void edit(selected.id); }} />}</SheetPresence>
      <TaskSheet form={form} onClose={() => setForm(null)} />
      <DeleteSheet row={deleting} onClose={() => setDeleting(null)} />
    </>
  );
}

function Alarm({ row, onDetail, onEdit, onDelete }: { row: AutomationRow; onDetail: () => void; onEdit: () => void; onDelete: () => void }) {
  const [menu, setMenu] = useState(false);
  const pop = usePresence(menu ? true : null);
  useDismiss(menu, () => setMenu(false));
  const pick = (f: () => void) => () => {
    setMenu(false);
    f();
  };
  return (
    <div className={`alarm ${row.enabled ? "" : "off"}`}>
      <div className="grow" style={{ minWidth: 0 }}>
        <div className="tm">{row.time}</div>
        <button className="nm ell" onClick={onDetail}>{row.name} ›</button>
        <div className="s ell">{row.meta}</div>
        <div className="s alarm-last">
          <span className="ell">
          {row.bad ? (
            <span className="bad">
              <CircleAlert />
              {row.last}
            </span>
          ) : row.running ? (
            <>
              <span className="spin" /> {row.last}
            </>
          ) : (
            row.last
          )}
          </span>
          {row.session && (
            <>
              <button onClick={() => act(Versta.openSession(row.session!))}>{t.openSessionLink()} ›</button>
            </>
          )}
        </div>
      </div>
      <span style={{ position: "relative", display: "inline-flex", alignItems: "center", gap: 2 }}>
        <IconButton title={t.runNow()} disabled={row.running} onClick={() => act(Versta.runAutomation(row.id))}>
          <Play />
        </IconButton>
        <IconButton title={t.automationMore()} onPointerDown={(e) => e.stopPropagation()} onClick={() => setMenu(!menu)} aria-expanded={menu}>
          <Ellipsis />
        </IconButton>
        {pop.shown && (
          <Menu motion style={{ position: "absolute", right: 0, top: 30, width: 180, transformOrigin: "100% 0", zIndex: 6 }} ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
            <MenuItem onClick={pick(onEdit)}>
              {t.edit()}
            </MenuItem>
            <MenuItem onClick={pick(() => act(Versta.duplicateAutomation(row.id)))}>
              {t.duplicate()}
            </MenuItem>
            <hr />
            <MenuItem danger onClick={pick(onDelete)}>
              {t.delete()}
            </MenuItem>
          </Menu>
        )}
      </span>
      <Toggle on={row.enabled} label={row.name} onChange={(on) => act(Versta.enableAutomation(row.id, on))} />
    </div>
  );
}

const repeats = () => [
  { id: "daily", name: t.repeatDaily() },
  { id: "weekdays", name: t.repeatWeekdays() },
  { id: "weekly", name: t.repeatWeeklyMenu() },
  { id: "hourly", name: t.repeatHourly() },
  { id: "every", name: t.triggerEvery() },
  { id: "cron", name: t.repeatCron() },
];
const weekdays = () =>
  [t.weekday1, t.weekday2, t.weekday3, t.weekday4, t.weekday5, t.weekday6, t.weekday0].map((name, i) => ({ id: String((i + 1) % 7), name: name() }));
const modes = () => [
  { id: "ask", name: t.modeAsk() },
  { id: "auto", name: t.modeAuto() },
  { id: "full", name: t.taskFull() },
];
const intervals = ["15m", "30m", "1h", "2h", "6h", "12h"];

let setAside: AutomationForm | null = null;

/** TaskSheet writes a scheduled task: name, instructions, trigger, project, permissions. */
function TaskSheet({ form, onClose }: { form: AutomationForm | null; onClose: () => void }) {
  const sheet = usePresence(form);
  const [confirm, setConfirm] = useState(false);
  const [f, setF] = useState<AutomationForm | null>(form);
  const [hint, setHint] = useState({ text: "", bad: false });
  useEffect(() => {
    if (form) { setF(form); setConfirm(false); }
  }, [form]);
  const page = useView((s) => s.autoPage);
  const engines = useView((s) => s.app.engines);
  const open = form !== null, engine = f?.engine ?? "", model = f?.model.trim() ?? "";
  useEffect(() => {
    if (open) void act(Versta.pickTaskModel(true, engine, model));
  }, [open, engine, model]);
  useEffect(() => {
    if (open) return () => void act(Versta.pickTaskModel(false, "", ""));
  }, [open]);
  const trig = f?.trigger;
  useEffect(() => {
    if (!trig) return;
    let live = true;
    Versta.nextRun(trig).then(
      (text) => live && setHint({ text, bad: false }),
      (e: unknown) => live && setHint({ text: String((e as Error)?.message ?? e), bad: true }),
    );
    return () => {
      live = false;
    };
  }, [trig?.repeat, trig?.at, trig?.weekday, trig?.every, trig?.cron]); // eslint-disable-line react-hooks/exhaustive-deps
  if (!sheet.shown || !f) return null;
  const set = (p: Partial<AutomationForm>) => setF({ ...f, ...p });
  const setT = (p: Partial<Trigger>) => setF({ ...f, trigger: { ...f.trigger, ...p } });
  const tr = f.trigger;
  // A task names no account: Ogma runs it with the default one.
  const agents: AgentOption[] = f.agents.map(a => ({ ...(engines?.find(e => e.id === a.id) ?? a), ...(!a.id && { providers: undefined }) }));
  const agent = agents.find(a => a.id === f.engine);
  const provider = agent?.providers && (model.includes("/") ? model.slice(0, model.indexOf("/")) : agent.provider);
  // The levels of another pick are not those of this one.
  const offer = page?.task?.engine === engine ? page.task : undefined;
  const levels = offer?.model === model ? offer.efforts : [];
  const commit = () => act(Versta.saveAutomation({ ...f, agents: [], confirmFull: f.mode === "full" }).then(onClose));
  const save = () => f.mode === "full" ? setConfirm(true) : commit();
  const ready = f.name.trim() !== "" && f.prompt.trim() !== "" && !hint.bad && !!agent;
  return (
    <>
    <Sheet
      className="task-sheet"
      wide
      ref={sheet.ref}
      hidden={sheet.hidden}
      onDismiss={onClose}
      aria-label={f.id ? t.editAutomation() : t.newAutomation()}
      onKeyDown={(e) => {
        if (e.key === "Enter" && e.metaKey && !composing(e.nativeEvent) && ready && !confirm) { e.preventDefault(); save(); }
      }}
    >
      <h4>{f.id ? t.editAutomation() : t.newAutomation()}</h4>
      <div className="task-scroll">
      <div className="lbl">{t.automationName()}</div>
      <Field aria-label={t.automationName()} className="name" autoFocus value={f.name} onChange={(e) => set({ name: e.target.value })} />
      <div className="lbl">{t.automationPrompt()}</div>
      <div className="prompt">
        <textarea aria-label={t.automationPrompt()} value={f.prompt} onChange={(e) => set({ prompt: e.target.value })} />
      </div>
      <div className="form">
        <div className="fr">
          <div className="t grow">{t.trigger()}</div>
          <span className="trig">
            <Select label={t.trigger()} value={tr.repeat} options={repeats()} onChange={(repeat) => setT({ repeat })} />
            {tr.repeat === "weekly" && <Select label={t.repeatWeeklyMenu()} value={String(tr.weekday ?? 1)} options={weekdays()} onChange={(d) => setT({ weekday: Number(d) })} />}
            {["daily", "weekdays", "weekly"].includes(tr.repeat) && <Field small type="time" aria-label={t.trigger()} value={tr.at ?? "09:00"} onChange={(e) => setT({ at: e.target.value })} />}
            {tr.repeat === "every" && <Select label={t.triggerEvery()} value={tr.every ?? "1h"} options={intervals.map((i) => ({ id: i, name: t.repeatEvery(i) }))} onChange={(every) => setT({ every })} />}
            {tr.repeat === "cron" && <Field className="mono" style={{ width: 150, height: 26 }} placeholder="0 9 * * 1-5" aria-label={t.cronExpression()} value={tr.cron ?? ""} onChange={(e) => setT({ cron: e.target.value })} />}
          </span>
        </div>
        <div className="fr">
          <div className={hint.bad ? "bad" : "s"} aria-live="polite">
            {!hint.bad && <b>{t.taskUpcoming()} </b>}{hint.text}<br />{t.taskMissed()}
          </div>
        </div>
        <div className="fr">
          <div className="t grow">{t.project()}</div>
          <button className="popup box" title={f.cwd} onClick={async () => {
            const dir = await Versta.pickFolder();
            if (dir) set({ cwd: dir });
          }}>
            <Folder />
            {f.cwd.split("/").filter(Boolean).pop() ?? f.cwd}
          </button>
        </div>
        <div className="fr">
          <div className="t grow">Agent</div>
          <AgentSelect label="Agent" value={f.engine} agents={agent ? agents : [{id: f.engine, name: t.taskUnavailable()}, ...agents]} provider={provider}
            onChange={(a, p) => set({engine: a.id, model: p?.model ?? "", effort: ""})} />
        </div>
        {agent && <div className="fr">
          <div className="t grow">{t.taskModel()}</div>
          {agent.signIn ? <Button small onClick={() => { setAside = f; act(Versta.signInAgent(f.engine)); }}>{f.engine ? t.signInAgent() : t.addAccount()}</Button> : <>
          <Field small list="task-models" aria-label={t.taskModel()} placeholder={offer?.default || t.taskModelID()}
            style={{width:"min(290px, 75%)"}} value={f.model} onChange={e => set({model: e.target.value, effort: ""})} />
          <datalist id="task-models">{offer?.models.filter(m => !provider || m.id.startsWith(provider + "/")).map(m => <option key={m.id} value={m.id}>{m.name}</option>)}</datalist></>}
        </div>}
        {!!agent && levels.length > 1 && <div className="fr">
          <div className="t grow">{t.reasoningEffort()}</div>
          <EffortSlider key={engine + "\0" + model} options={levels} value={levels.some(l => l.id === f.effort) ? f.effort : offer?.effort ?? ""} onChange={effort => set({effort})} />
        </div>}
        <div className="fr">
          <div className="t grow">{t.taskNotify()}</div>
          <Select label={t.taskNotify()} options={notifications()} value={f.notify} onChange={notify => set({notify})} />
        </div>
        <div className="fr">
          <div className="t grow">{t.permissionsLabel()}</div>
          <Select label={t.permissionsLabel()} value={f.mode} options={modes()} onChange={(mode) => set({ mode })} />
        </div>
      </div>
      </div>
      <div className="sbtns">
        <Button onClick={onClose}>
          {t.cancel()}
        </Button>
        <Button primary disabled={!ready} onClick={save}>
          {f.id ? t.save() : t.create()}
        </Button>
      </div>
    </Sheet>
    <SheetPresence>{confirm && <Sheet className="stacked" role="alertdialog" onDismiss={() => setConfirm(false)} aria-label={t.taskConfirm()}>
      <h3>{t.taskConfirm()}</h3>
      <p>{f.name}<br />{f.cwd}</p><p>{t.modeFullWarn()}</p>
      <div className="sbtns">
        <Button autoFocus onClick={() => setConfirm(false)}>{t.cancel()}</Button>
        <Button danger onClick={() => { setConfirm(false); commit(); }}>{t.taskAllow()}</Button>
      </div>
    </Sheet>}</SheetPresence>
    </>
  );
}

function DeleteSheet({ row, onClose }: { row: AutomationRow | null; onClose: () => void }) {
  const sheet = usePresence(row);
  if (!sheet.shown) return null;
  return (
    <Sheet ref={sheet.ref} hidden={sheet.hidden} onDismiss={onClose} role="alertdialog">
      <h3>{t.deleteAutomationTitle(sheet.shown.name)}</h3>
      <p>{t.deleteAutomationBody()}</p>
      <div className="sbtns">
        <Button autoFocus onClick={onClose}>
          {t.cancel()}
        </Button>
        <Button
          danger
          onClick={() => {
            onClose();
            act(Versta.deleteAutomation(sheet.shown!.id));
          }}
        >
          {t.delete()}
        </Button>
      </div>
    </Sheet>
  );
}

const notifications = () => [
  { id: "all", name: t.taskNotifyAll() },
  { id: "attention", name: t.taskNotifyAttention() },
  { id: "off", name: t.taskSilent() },
];

function TaskDetail({ row, close, edit }: { row: AutomationRow; close: () => void; edit: () => void }) {
  const page = useView(s => s.autoPage);
  const [pages, setPages] = useState([0]);
  const before = pages.at(-1)!;
  const scroll = useRef<HTMLDivElement>(null);
  useEffect(() => {
    act(Versta.automationHistory(row.id, before));
    scroll.current?.scrollTo({ top: 0 });
  }, [row.id, before]);
  useEffect(() => () => act(Versta.automationHistory("", 0)), []);
  const status: Record<string, string> = {
    ok: t.succeeded(), waiting: t.notifyWait(), error: t.failed(), running: t.runningNow(),
  };
  return (
    <Sheet wide className="task-sheet" onDismiss={close} aria-label={row.name}>
      <h4>{row.name}</h4>
      <div className="task-scroll" ref={scroll}>
        <p>{[row.time, row.meta].filter(Boolean).join(t.clauseSeparator())}</p>
        <p>{row.next || t.taskPausedFilter()}{t.clauseSeparator()}{notifications().find(n => n.id === (row.notify || "all"))?.name}</p>
        <p className="sel">{row.cwd}</p>
        <p className="sel">{row.prompt}</p>
        <h3 style={{marginTop: 18}}>{t.taskHistory()}</h3>
        {page?.historyId !== row.id ? <p>{t.loading()}</p> : <>
          {!page.runs?.length && <p>{t.neverRun()}</p>}
          {page.runs?.map(run => (
            <div className="task-run" key={run.id}>
              {run.started}{t.clauseSeparator()}{status[run.status] ?? run.status}
              {run.session && <> <button onClick={() => act(Versta.openSession(run.session))}>{t.openSessionLink()} ›</button></>}
              {run.error && <p className="sel bad">{run.error}</p>}
            </div>
          ))}
          {(pages.length > 1 || !!page.before) && <div className="task-pages">
            {pages.length > 1 && <Button small onClick={() => setPages(pages.slice(0,-1))}>{t.taskNewer()}</Button>}
            {!!page.before && <Button small onClick={() => setPages([...pages, page.before!])}>{t.taskOlder()}</Button>}
          </div>}
        </>}
      </div>
      <div className="sbtns">
        <Button onClick={edit}>{t.edit()}</Button>
        <Button primary onClick={close}>{t.close()}</Button>
      </div>
    </Sheet>
  );
}
