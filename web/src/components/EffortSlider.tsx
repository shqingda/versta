import { useState, useRef, type PointerEvent, type CSSProperties, type ReactNode } from "react";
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
  const pointer = useRef<number | null>(null);
  const [effectiveValue, choose] = usePendingValue(value);
  const index = drag ?? options.findIndex(o => o.id === effectiveValue);
  const selected = options[index];
  const compact = options.length > 7 || options.some(o => o.name.length > 10);
  const stopAt = (e: PointerEvent<HTMLInputElement>) => {
    const el = e.currentTarget;
    const box = el.getBoundingClientRect();
    // The thumb centre moves between the first and last label centres.
    const inset = box.width / Math.max(1, el.offsetWidth) * 8;
    const ratio = (e.clientX - box.left - inset) / Math.max(1, box.width - 2 * inset);
    return Math.round(Math.max(0, Math.min(1, ratio)) * (options.length - 1));
  };
  const cancel = () => { pointer.current = null; setDrag(null); };
  if (options.length < 2) return null;
  const commit = (i: number) => {
    setDrag(null);
    const item = options[i];
    if (item && item.id !== effectiveValue) {
      choose(item.id, () => onChange(item.id));
    }
  };
  return (
    <div className="effort-slider" style={{ "--stops": options.length } as CSSProperties}>
      <div><strong>{selected?.name ?? "—"}</strong>{trailing}</div>
      <input type="range" min={0} max={options.length - 1} step={1} value={Math.max(0, index)} data-unset={index < 0 || undefined}
        aria-label={t.reasoningEffort()} aria-valuetext={selected?.name ?? "—"}
        onPointerDown={e => {
          if (e.button !== 0 || pointer.current !== null) return;
          e.preventDefault();
          e.currentTarget.focus({ preventScroll: true });
          e.currentTarget.setPointerCapture(e.pointerId);
          pointer.current = e.pointerId;
          setDrag(stopAt(e));
        }}
        onPointerMove={e => {
          if (pointer.current === e.pointerId) setDrag(stopAt(e));
        }}
        onPointerUp={e => {
          if (pointer.current !== e.pointerId) return;
          pointer.current = null;
          commit(stopAt(e));
        }}
        onChange={e => { if (pointer.current === null) commit(e.currentTarget.valueAsNumber); }}
        onKeyDownCapture={e => {
          if (["ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Home", "End"].includes(e.key)) e.stopPropagation();
        }}
        onLostPointerCapture={cancel} onPointerCancel={cancel} />
      <div className={compact ? "effort-stops dense" : "effort-stops"}>
        {options.map((o, i) => <button type="button" key={o.id} title={o.name} aria-label={o.name} aria-pressed={index === i}
          onClick={() => commit(i)}>{o.name}</button>)}
      </div>
    </div>
  );
}
