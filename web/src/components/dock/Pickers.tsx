import { Check, Folder, GitBranch, ListChecks, Target, X } from "lucide-react";
import { type ReactNode, useState } from "react";
import { act } from "../../actions";
import { useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Choices, Menu, MenuItem, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import { ContextPopover } from "./ContextPopover";

const modes = [
  { id: "ask", name: () => t.modeAsk(), sub: () => t.modeAskShort() },
  { id: "auto", name: () => t.modeAuto(), sub: () => t.modeAutoShort() },
  { id: "full", name: () => t.modeFull(), sub: () => t.modeFullShort() },
];

/** 输入框下方的一排：模型、权限，新会话还有项目、分支和工作树。 */
export function Pickers({ tall }: { tall: boolean }) {
  const current = useView((s) => s.current);
  const composer = useView((s) => s.composer);
  const projects = useView((s) => s.projects);
  const app = useView((s) => s.app);
  if (!current) {
    return (
      <div className="cfoot">
        {tall && app && !app.cwd && (
          <button className="popup" onClick={() => act(Versta.chooseFolder())}>
            <Folder />
            {t.chooseProject()}
          </button>
        )}
      </div>
    );
  }
  const ctx = Math.round((current.context ?? 0) * 100);
  const fresh = !!composer?.fresh;
  const engineTag = current.external ? <span className="ctx">{current.external}</span> : null;
  const compactEfforts = current.efforts.filter((e) => e.id === "" || e.id === "low" || e.id === "medium" || e.id === "high");
  const model = current.models.length > 0 || current.model ? (
    <Picker
      width={240}
      label={
        <>
          {current.model || t.defaultModel()}
          {current.effortName && <span className="sub">{current.effortName}</span>}
        </>
      }
      items={current.models.map((m) => ({ id: m.id, name: m.name, on: m.id === current.modelId }))}
      onPick={(id) => act(Versta.setModel(id))}
      extra={
        compactEfforts.length > 0 ? (
          <>
            <hr />
            <div className="ph2">{t.reasoningEffort()}</div>
            <div style={{ padding: "2px 6px 6px" }}>
              <Choices className="seg plain" aria-label={t.reasoningEffort()} style={{ width: "100%", display: "flex" }}>
                {compactEfforts.map((e) => (
                  <button
                    key={e.id}
                    type="button"
                    role="radio"
                    aria-checked={e.id === (current.effort ?? "")}
                    className={e.id === (current.effort ?? "") ? "on" : ""}
                    style={{ flex: 1, justifyContent: "center", padding: "0 6px" }}
                    onClick={() => act(Versta.setEffort(e.id))}
                  >
                    {e.name}
                  </button>
                ))}
              </Choices>
            </div>
          </>
        ) : undefined
      }
    />
  ) : null;
  const mode = (
    <Picker
      width={250}
      danger={current.mode === "full"}
      label={modes.find((m) => m.id === current.mode)?.name() ?? current.mode}
      items={modes.map((m) => ({ id: m.id, name: m.name(), sub: m.sub(), on: m.id === current.mode, danger: m.id === "full" }))}
      onPick={(id) => act(Versta.setMode(id))}
    />
  );
  const plan = composer?.plan ? (
    <button className="popup on" title={t.planModeOff()} onClick={() => act(Versta.setPlan(false))}>
      <ListChecks />
      {t.planMode()}
      <X className="ud" />
    </button>
  ) : null;
  const goal = composer?.goal ? (
    <button className="popup on" title={bi("退出 Goal 模式", "Exit Goal Mode")} onClick={() => act(Versta.setAgent(""))}>
      <Target />
      Goal
      <X className="ud" />
    </button>
  ) : null;
  if (fresh && composer) {
    const folders = projects ? projects.order.map((id) => projects.byId[id]!).filter(Boolean) : [];
    return (
      <div className="cfoot">
        {engineTag}
        {model}
        {mode}
        {plan}
        {goal}
        <span className="grow" />
        <Picker
          right
          icon={<Folder />}
          label={composer.project}
          items={[...folders.map((p) => ({ id: p.cwd, name: p.name, on: p.cwd === current.projectDir })), { id: "", name: t.otherFolder() }]}
          onPick={async (cwd) => {
            const dir = cwd || (await Versta.pickFolder());
            if (dir && dir !== current.projectDir) act(Versta.moveNewSession(dir));
          }}
        />
        {composer.branch && (
          <Picker
            right
            icon={<GitBranch />}
            label={composer.branch}
            items={(composer.branches?.length ? composer.branches : [composer.branch]).map((b) => ({ id: b, name: b, on: b === composer.branch }))}
            onPick={(b) => b !== composer.branch && act(Versta.checkout(b))}
          />
        )}
        {composer.canWorktree && (
          <button className="ck" role="checkbox" aria-checked={!!composer.worktree} title={t.worktreeNote()} onClick={() => act(Versta.setWorktree(!composer.worktree))}>
            <i>{composer.worktree && <Check />}</i>
            {t.separateWorktree()}
          </button>
        )}
      </div>
    );
  }
  return (
    <div className="cfoot">
      {engineTag}
      {model}
      {mode}
      {plan}
      {goal}
      <span className="grow" />
      {!current.external && <ContextPopover current={current} pct={ctx} />}
    </div>
  );
}

type Item = { id: string; name: string; sub?: string; on?: boolean; danger?: boolean };

/** 输入框下方的一个弹出按钮和它的菜单。 */
function Picker({ label, icon, items, onPick, right, width = 220, extra, danger }: {
  label: ReactNode;
  icon?: ReactNode;
  items: Item[];
  onPick: (id: string) => void;
  right?: boolean;
  width?: number;
  extra?: ReactNode;
  danger?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  return (
    <span style={{ position: "relative" }}>
      <button className={`popup ${open ? "open" : ""} ${danger ? "red" : ""}`} onPointerDown={(e) => e.stopPropagation()} onClick={() => setOpen(!open)} aria-expanded={open}>
        {icon}
        {label}
      </button>
      {pop.shown && (
        <Menu motion className={right ? "menu r" : "menu"} style={{ width }} ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
          {items.map((it) => (
            <MenuItem
              key={it.id}
              className={`${it.danger ? "danger" : ""}`}
              style={it.sub ? { height: 40 } : undefined}
              onClick={() => {
                setOpen(false);
                onPick(it.id);
              }}
            >
              <span className="ck">{it.on && <Check />}</span>
              <span className="ell">
                {it.name}
                {it.sub && (
                  <span className="d" style={{ display: "block", fontSize: 11.5 }}>
                    {it.sub}
                  </span>
                )}
              </span>
            </MenuItem>
          ))}
          {extra}
        </Menu>
      )}
    </span>
  );
}
