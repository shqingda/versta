import { useLayoutEffect, useRef, type ComponentProps, type KeyboardEvent, type ReactNode } from "react";

/**
 * Choices holds radios or tabs: Tab stops at the chosen one, and the arrow
 * keys choose the next, as in the system's own groups.
 */
export function Choices({ role = "radiogroup", ...props }: ComponentProps<"div">) {
  const root = useRef<HTMLDivElement>(null);
  const items = () => [...root.current!.querySelectorAll<HTMLButtonElement>("[role=radio], [role=tab]")];
  const chosen = (el: Element) => el.getAttribute("aria-checked") === "true" || el.getAttribute("aria-selected") === "true";
  useLayoutEffect(() => {
    const all = items();
    const stop = all.find(chosen) ?? all[0];
    for (const el of all) el.tabIndex = el === stop ? 0 : -1;
  });
  const onKeyDown = (e: KeyboardEvent) => {
    const step = { ArrowLeft: -1, ArrowUp: -1, ArrowRight: 1, ArrowDown: 1 }[e.key];
    const all = items().filter((el) => !el.disabled);
    const i = all.indexOf(e.target as HTMLButtonElement);
    if (!step || i < 0 || e.metaKey || e.ctrlKey || e.altKey) return;
    e.preventDefault();
    const next = all[(i + step + all.length) % all.length]!;
    next.focus();
    next.click();
  };
  return <div ref={root} role={role} onKeyDown={onKeyDown} {...props} />;
}

/** Toggle is a switch: a button with role="switch". */
export function Toggle({ on, label, onChange, disabled }: { on: boolean; label: string; onChange: (on: boolean) => void; disabled?: boolean }) {
  return <button type="button" className="tog" role="switch" aria-checked={on} aria-label={label} disabled={disabled} onClick={() => onChange(!on)} />;
}

/** Select is a native pop-up button: the system draws its menu. Options that follow each other with the same group go under its name. */
export function Select({ value, options, onChange, label, style }: { value: string; options: { id: string; name: string; group?: string }[]; onChange: (v: string) => void; label?: string; style?: React.CSSProperties }) {
  const groups: { name?: string; options: typeof options }[] = [];
  for (const o of options) {
    if (groups.at(-1)?.name !== o.group || !groups.length) groups.push({ name: o.group, options: [] });
    groups.at(-1)!.options.push(o);
  }
  const rows = (list: typeof options) => list.map((o) => <option key={o.id} value={o.id}>{o.name}</option>);
  return (
    <select className="popup box" style={style} value={value} aria-label={label} onChange={(e) => onChange(e.target.value)}>
      {groups.map((g, i) => g.name ? <optgroup key={i} label={g.name}>{rows(g.options)}</optgroup> : rows(g.options))}
    </select>
  );
}

/** Row is a line of a grouped form: what it is, what it does, its control. */
export function Row({ title, sub, warn, children }: { title: ReactNode; sub?: ReactNode; warn?: boolean; children?: ReactNode }) {
  return (
    <div className="fr" role="group" aria-label={typeof title === "string" ? title : undefined}>
      <div className="grow" style={{ minWidth: 0 }}>
        <div className="t">{title}</div>
        {sub && <div className={`s ${warn ? "warnline" : ""}`}>{sub}</div>}
      </div>
      {children}
    </div>
  );
}

/** Segmented is a small segmented control. */
export function Segmented({ value, options, onChange }: { value: string; options: { id: string; name: string }[]; onChange: (v: string) => void }) {
  return (
    <Choices className="seg plain">
      {options.map((o) => (
        <button key={o.id} type="button" role="radio" aria-checked={o.id === value} className={o.id === value ? "on" : ""} onClick={() => onChange(o.id)}>
          {o.name}
        </button>
      ))}
    </Choices>
  );
}
