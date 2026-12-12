import { useControl } from "../hooks";
import { Button, Field, IconButton, Menu, MenuItem, Sheet } from "./UI";
import { ToolButton, ToolGroup } from "./Tools";
import { useEffect, useState } from "react";
import { CircleAlert, Ellipsis, Folder, Play, Plus } from "lucide-react";
import { PanelLeft } from "./Icons";
import { messages as t } from "../locales";
import { Versta, type AutomationForm, type AutomationRow, type Trigger } from "../mygo";
import { useDismiss, useView } from "../hooks";
import { usePresence } from "../motion";
import { act } from "../actions";
import { FormBones } from "./Bones";
import { Select, Toggle } from "./Controls";

/**
 * Automations is the scheduled tasks page, laid out as the Clock app's
 * alarms. Go words every line; the page holds only the open sheet's draft.
 */
export function Automations({ sidebar, onToggle }: { sidebar: boolean; onToggle: () => void }) {
  const page = useView((s) => s.autoPage);
  const rows = useView((s) => s.automations);
  const [form, setForm] = useState<AutomationForm | null>(null);
  const [deleting, setDeleting] = useState<AutomationRow | null>(null);
  const edit = async (id: string) => setForm(await Versta.automationForm(id));
  useControl("schedule", () => { void edit(""); });
  if (!page) return null;
  const list = rows ? rows.order.map((id) => rows.byId[id]!).filter(Boolean) : [];
  return (
    <>
      <div className="tb">
        {!sidebar && (
          <ToolGroup>
            <ToolButton title={t.showSidebar() + " ⌘B"} onClick={onToggle}>
              <PanelLeft />
            </ToolButton>
          </ToolGroup>
        )}
        <div className="tt">
          <b>{t.automations()}</b>
          <span>{page.subtitle}</span>
        </div>
        <span className="grow" />
        <ToolGroup>
          <ToolButton title={t.newAutomation()} onClick={() => edit("")}>
            <Plus />
          </ToolButton>
        </ToolGroup>
      </div>
      <div className="page">
        <div className="pcol">
          {page.loading ? (
            <FormBones />
          ) : list.length === 0 ? (
            <div className="empty" style={{ position: "static", marginTop: 80 }}>
              <h3>{t.automations()}</h3>
              <p>{t.automationsEmpty()}</p>
              <Button primary onClick={() => edit("")}>
                {t.newAutomation()}
              </Button>
            </div>
          ) : (
            <div className="form">
              {list.map((r) => (
                <Alarm key={r.id} row={r} onEdit={() => edit(r.id)} onDelete={() => setDeleting(r)} />
              ))}
            </div>
          )}
          <div className="gfoot">{page.foot}</div>
        </div>
      </div>
      <TaskSheet form={form} onClose={() => setForm(null)} />
      <DeleteSheet row={deleting} onClose={() => setDeleting(null)} />
    </>
  );
}

function Alarm({ row, onEdit, onDelete }: { row: AutomationRow; onEdit: () => void; onDelete: () => void }) {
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
        <div className="nm ell">{row.name}</div>
        <div className="s ell">{row.meta}</div>
        <div className="s ell">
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
          {row.session && (
            <>
              {" · "}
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
  { id: "full", name: t.modeFull() },
];
const intervals = ["15m", "30m", "1h", "2h", "6h", "12h"];

/** TaskSheet writes a scheduled task: name, instructions, trigger, project, permissions. */
function TaskSheet({ form, onClose }: { form: AutomationForm | null; onClose: () => void }) {
  const sheet = usePresence(form);
  const [f, setF] = useState<AutomationForm | null>(form);
  const [hint, setHint] = useState({ text: "", bad: false });
  useEffect(() => {
    if (form) setF(form);
  }, [form]);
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
  const save = () => act(Versta.saveAutomation(f).then(onClose));
  const ready = f.name.trim() !== "" && f.prompt.trim() !== "" && !hint.bad;
  return (
    <>
      <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={onClose} />
      <Sheet
        wide
        ref={sheet.ref}
        hidden={sheet.hidden}
        role="dialog"
        aria-label={f.id ? t.editAutomation() : t.newAutomation()}
        onKeyDown={(e) => {
          if (e.key === "Escape") onClose();
          else if (e.key === "Enter" && e.metaKey && ready) save();
        }}
      >
        <h4>{f.id ? t.editAutomation() : t.newAutomation()}</h4>
        <div className="lbl">{t.automationName()}</div>
        <Field className="name" autoFocus value={f.name} onChange={(e) => set({ name: e.target.value })} />
        <div className="lbl">{t.automationPrompt()}</div>
        <div className="prompt">
          <textarea value={f.prompt} onChange={(e) => set({ prompt: e.target.value })} />
        </div>
        <div className="form">
          <div className="fr">
            <div className="t grow">{t.trigger()}</div>
            <span className="trig">
              <Select label={t.trigger()} value={tr.repeat} options={repeats()} onChange={(repeat) => setT({ repeat })} />
              {tr.repeat === "weekly" && <Select value={String(tr.weekday ?? 1)} options={weekdays()} onChange={(d) => setT({ weekday: Number(d) })} />}
              {["daily", "weekdays", "weekly"].includes(tr.repeat) && <Field small type="time" value={tr.at ?? "09:00"} onChange={(e) => setT({ at: e.target.value })} />}
              {tr.repeat === "every" && <Select value={tr.every ?? "1h"} options={intervals.map((i) => ({ id: i, name: t.repeatEvery(i) }))} onChange={(every) => setT({ every })} />}
              {tr.repeat === "cron" && <Field className="mono" style={{ width: 150, height: 26 }} placeholder="0 9 * * 1-5" aria-label={t.cronExpression()} value={tr.cron ?? ""} onChange={(e) => setT({ cron: e.target.value })} />}
            </span>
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
            <div className="grow">
              <div className="t">{t.permissionsLabel()}</div>
              <div className="s">{t.unattendedNote()}</div>
            </div>
            <Select value={f.mode} options={modes()} onChange={(mode) => set({ mode })} />
          </div>
        </div>
        <div className="sbtns">
          <span className={`hint ${hint.bad ? "bad" : ""}`}>{hint.text}</span>
          <Button onClick={onClose}>
            {t.cancel()}
          </Button>
          <Button primary disabled={!ready} onClick={save}>
            {f.id ? t.save() : t.create()}
          </Button>
        </div>
      </Sheet>
    </>
  );
}

function DeleteSheet({ row, onClose }: { row: AutomationRow | null; onClose: () => void }) {
  const sheet = usePresence(row);
  if (!sheet.shown) return null;
  return (
    <>
      <div className="scrim m-scrim" hidden={sheet.hidden} onPointerDown={onClose} />
      <Sheet ref={sheet.ref} hidden={sheet.hidden} role="alertdialog" onKeyDown={(e) => e.key === "Escape" && onClose()}>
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
    </>
  );
}
