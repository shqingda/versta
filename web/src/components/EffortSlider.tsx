import { useState, type CSSProperties, type ReactNode } from "react";
import { usePendingValue } from "../app/usePendingValue";
import { messages as t } from "../locales";
import type { Option } from "../mygo";

// Keep dragging local. Only the final stop should write session preferences,
// and keep the committed stop visible until the updated prop arrives so the
// header label and thumb never flash back to the previous effort level.
export function EffortSlider({ options, value, onChange, trailing }: {
  options: Option[]; value: string; onChange: (id: string) => void | Promise<unknown>; trailing?: ReactNode;
}) {
  const [drag, setDrag] = useState<number | null>(null);
  const [effectiveValue, choose] = usePendingValue(value);
  const index = drag ?? Math.max(0, options.findIndex(o => o.id === effectiveValue));
  const selected = options[index];
  if (!selected || options.length < 2) return null;
  const commit = (i: number) => {
    setDrag(null);
    const item = options[i];
    if (item && item.id !== effectiveValue) {
      choose(item.id, () => onChange(item.id));
    }
  };
  return (
    <div className="effort-slider" style={{ "--stops": options.length } as CSSProperties}>
      <div><strong>{selected.name}</strong>{trailing}</div>
      <input type="range" min={0} max={options.length - 1} step={1} value={index}
        aria-label={t.reasoningEffort()} aria-valuetext={selected.name}
        onPointerDown={e => { e.currentTarget.setPointerCapture(e.pointerId); setDrag(index); }}
        onChange={e => drag === null ? commit(e.target.valueAsNumber) : setDrag(e.target.valueAsNumber)}
        onPointerUp={e => commit(e.currentTarget.valueAsNumber)}
        onLostPointerCapture={() => setDrag(null)} onPointerCancel={() => setDrag(null)} />
      <div className="effort-stops">
        {options.map((o, i) => <button type="button" key={o.id} title={o.name} aria-pressed={index === i}
          onClick={() => commit(i)}>{o.name}</button>)}
      </div>
    </div>
  );
}
