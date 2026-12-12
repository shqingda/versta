import type { ReactNode } from "react";

/** Toggle is a switch: a button with role="switch". */
export function Toggle({ on, label, onChange, disabled }: { on: boolean; label: string; onChange: (on: boolean) => void; disabled?: boolean }) {
  return <button type="button" className="tog" role="switch" aria-checked={on} aria-label={label} disabled={disabled} onClick={() => onChange(!on)} />;
}

/** Select is a native pop-up button: the system draws its menu. */
export function Select({ value, options, onChange, label }: { value: string; options: { id: string; name: string }[]; onChange: (v: string) => void; label?: string }) {
  return (
    <select className="popup box" value={value} aria-label={label} onChange={(e) => onChange(e.target.value)}>
      {options.map((o) => (
        <option key={o.id} value={o.id}>
          {o.name}
        </option>
      ))}
    </select>
  );
}

/** Row is a line of a grouped form: what it is, what it does, its control. */
export function Row({ title, sub, warn, children }: { title: ReactNode; sub?: ReactNode; warn?: boolean; children?: ReactNode }) {
  return (
    <div className="fr">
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
    <span className="seg plain" role="radiogroup">
      {options.map((o) => (
        <button key={o.id} type="button" role="radio" aria-checked={o.id === value} className={o.id === value ? "on" : ""} onClick={() => onChange(o.id)}>
          {o.name}
        </button>
      ))}
    </span>
  );
}
