import { composing } from "../../keys";
import { Check, ChevronDown, ChevronRight, Folder, FolderX, GitBranch, ListChecks, Search, Target, X } from "lucide-react";
import { type ReactNode, useEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { EffortSlider } from "../EffortSlider";
import { Menu, MenuItem, usePresence } from "@versta/ui";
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
          <button className="popup glass" onClick={() => act(Versta.chooseFolder())}>
            <Folder />
            {t.chooseProject()}
          </button>
        )}
      </div>
    );
  }
  const ctx = Math.round((current.context ?? 0) * 100);
  const fresh = !!composer?.fresh;
  // Before the first message another agent can still replace this empty
  // session. The built-in one is not labeled, so a new session starts at the
  // model, the same as an Ogma session already in progress.
  const engines = app?.engines ?? [];
  const engineId = current.external ? engines.find((a) => a.name === current.external)?.id ?? "" : "";
  const engineTag = fresh && engineId !== "" ? (
    <select
      className="ctx engine-tag engine-pick"
      aria-label={t.engineDefault()}
      value={engineId}
      onChange={(e) => act(Versta.newWithEngine(e.target.value))}
    >
      {engines.map((a) => <option key={a.id} value={a.id}>{a.name}</option>)}
    </select>
  ) : current.external ? <span className="ctx engine-tag">{current.external}</span> : null;
  const efforts = current.efforts;
  const model = current.models.length > 0 || current.model ? (
    <Picker
      className="pk-model"
      width={efforts.length > 4 ? 296 : 256}
      searchable
      label={
        <>
          {current.model || t.defaultModel()}
          {current.effortName && <span className="sub">{current.effortName}</span>}
        </>
      }
      items={current.models.map((m) => ({ id: m.id, name: m.name, on: m.id === current.modelId }))}
      onPick={(id) => act(Versta.setModel(id))}
      footer={efforts.length > 1 ? (toggle, expanded) => (
        <EffortSlider key={current.id} options={efforts} value={current.effort ?? ""}
          onChange={id => Versta.setEffort(id)}
          trailing={<button className="ell" aria-expanded={expanded} onClick={toggle}>
            {current.model || t.defaultModel()}{expanded ? <ChevronDown aria-hidden /> : <ChevronRight aria-hidden />}
          </button>} />
      ) : undefined}
    />
  ) : null;
  const mode = (
    <Picker
      width={306}
      heading={bi("何时需要你批准？", "When should Versta ask for approval?")}
      className="approval-picker"
      label={modes.find((m) => m.id === current.mode)?.name() ?? current.mode}
      items={modes.map((m) => ({ id: m.id, name: m.id === "full" ? t.modeFullAccess() : m.name(), sub: m.sub(), on: m.id === current.mode }))}
      onPick={(id) => act(Versta.setMode(id))}
    />
  );
  const plan = composer?.plan ? (
    <button className="popup glass on" title={t.planModeOff()} onClick={() => act(Versta.setPlan(false))}>
      <ListChecks />
      {t.planMode()}
      <X className="ud" />
    </button>
  ) : null;
  const goal = composer?.goal ? (
    <button className="popup glass on" title={bi("退出 Goal 模式", "Exit Goal Mode")} onClick={() => act(Versta.setAgent(""))}>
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
        {/* Drop the fading menu before branch controls move its anchor. */}
        <Picker
          key={current.projectDir}
          right
          className="pk-ctx"
          icon={composer.project ? <Folder /> : <FolderX />}
          label={composer.project || bi("无项目", "No Project")}
          items={[
            ...folders.filter(p => !p.omitted).map((p) => ({ id: p.cwd, name: p.name, on: p.cwd === current.projectDir, remove: () => act(Versta.omitFolder(p.cwd)) })),
            { id: "__other__", name: t.otherFolder() },
            { id: "__no_project__", name: bi("无项目", "No Project"), on: !composer.project },
          ]}
          onPick={async (id) => {
            if (id === "__no_project__") {
              if (composer.project) act(Versta.moveNewSession("__no_project__"));
              return;
            }
            const dir = id === "__other__" ? await Versta.pickFolder() : id;
            if (dir && (dir !== current.projectDir || id === "__other__")) act(Versta.moveNewSession(dir));
          }}
        />
        {composer.branch && (
          <Picker
            right
            className="pk-ctx"
            icon={<GitBranch />}
            label={composer.branch}
            items={(composer.branches?.length ? composer.branches : [composer.branch]).map((b) => ({ id: b, name: b, on: b === composer.branch }))}
            onPick={(b) => b !== composer.branch && act(Versta.checkout(b))}
          />
        )}
        {composer.canWorktree && (
          <button
            className="popup glass ck"
            role="checkbox"
            aria-checked={!!composer.worktree}
            title={`${t.separateWorktree()} · ${t.worktreeNote()}`}
            onClick={() => act(Versta.setWorktree(!composer.worktree))}
          >
            <i>{composer.worktree && <Check />}</i>
            <span className="ck-label">{t.separateWorktree()}</span>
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
      <ContextPopover current={current} pct={ctx} />
    </div>
  );
}

type Item = { id: string; name: string; sub?: string; on?: boolean; remove?: () => void };

/** 输入框下方的一个弹出按钮和它的菜单。 */
function Picker({ heading, label, icon, items, onPick, right, width = 220, footer, searchable, className }: {
  heading?: string;
  label: ReactNode;
  icon?: ReactNode;
  items: Item[];
  onPick: (id: string) => void;
  right?: boolean;
  width?: number;
  footer?: (toggle: () => void, expanded: boolean) => ReactNode;
  searchable?: boolean;
  className?: string;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const pop = usePresence(open ? true : null);
  useDismiss(open, () => setOpen(false));
  const [expanded, setExpanded] = useState(false);
  const showList = !footer || expanded;
  const showSearch = showList && !!searchable && items.length >= 6;
  useEffect(() => {
    if (!open) {
      setQuery("");
      setExpanded(false);
      return;
    }
    if (showSearch) {
      requestAnimationFrame(() => searchRef.current?.focus());
    }
  }, [open, showSearch]);
  useEffect(() => {
    if (listRef.current) listRef.current.scrollTop = 0;
  }, [query]);
  const q = query.trim().toLowerCase();
  const visible = q ? items.filter((it) => it.name.toLowerCase().includes(q) || it.id.toLowerCase().includes(q)) : items;
  const structured = showSearch || !!footer;
  return (
    <span className={`pk-wrap ${className ?? ""}`} style={{ position: "relative" }}>
      <button className={`popup glass ${open ? "open" : ""}`} data-approval={heading ? items.find(item => item.on)?.id : undefined} onPointerDown={(e) => e.stopPropagation()} onClick={() => setOpen(!open)} aria-expanded={open}>
        {icon}
        <span className="pk-lbl ell">{label}</span>
      </button>
      {pop.shown && (
        <Menu
          motion
          className={`${heading ? "approval-menu" : ""} ${right ? "menu r" : "menu"} ${structured ? "picker-menu" : ""} ${showSearch ? "has-search" : ""}`}
          style={{ width }}
          ref={pop.ref}
          hidden={pop.hidden}
          onPointerDown={(e) => e.stopPropagation()}
        >
          {heading && <div className="approval-heading">{heading}</div>}
          {footer && <div className="picker-foot">{footer(() => setExpanded(!expanded), expanded)}</div>}
          {showSearch && (
            <div className="picker-search">
              <Search aria-hidden />
              <input
                ref={searchRef}
                data-handles-escape=""
                type="text"
                value={query}
                placeholder={bi("搜索模型…", "Search models…")}
                aria-label={bi("搜索模型", "Search models")}
                onChange={(e) => setQuery(e.target.value)}
                onKeyDown={(e) => {
                  if (composing(e.nativeEvent)) return;
                  if (e.key === "Escape") {
                    e.stopPropagation();
                    if (query) setQuery("");
                    else setOpen(false);
                  } else if (e.key === "Enter" && visible.length > 0) {
                    e.preventDefault();
                    setOpen(false);
                    onPick(visible[0]!.id);
                  }
                }}
              />
              {query && (
                <button type="button" className="picker-clear" aria-label={bi("清除", "Clear")} onClick={() => { setQuery(""); searchRef.current?.focus(); }}>
                  <X />
                </button>
              )}
            </div>
          )}
          {showList && <div ref={listRef} className={structured ? "picker-list" : undefined}>
            {visible.map((it) => {
              const option = (
                <MenuItem
                  key={it.id}
                  className={heading ? `approval-${it.id}` : undefined}
                  aria-current={heading && it.on ? "true" : undefined}
                  onClick={() => {
                    setOpen(false);
                    onPick(it.id);
                  }}
                >
                  <span className="ck">{it.on && <Check />}</span>
                  <span className={heading ? "approval-copy" : "ell"}>
                    {it.name}
                    {it.sub && (
                      <span className="d">
                        {it.sub}
                      </span>
                    )}
                  </span>
                </MenuItem>
              );
              if (!it.remove) return option;
              const label = bi("从列表移除", "Remove from list");
              return (
                <div key={it.id} className="folder-option">
                  {option}
                  <button type="button" className="folder-remove" role="menuitem"
                    title={label} aria-label={label + " " + it.name}
                    onClick={() => { setOpen(false); it.remove?.(); }}>
                    <X />
                  </button>
                </div>
              );
            })}
            {visible.length === 0 && (
              <div className="picker-empty">{bi("没有匹配的模型", "No matching models")}</div>
            )}
          </div>}
        </Menu>
      )}
    </span>
  );
}
