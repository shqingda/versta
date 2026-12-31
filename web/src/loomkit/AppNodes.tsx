import { useRef, useState, type CSSProperties } from "react";
import { Button } from "@versta/ui";
import { AppDrawing } from "./appDrawing";
import { Metrics, type AppProps } from "./PanelView";
import type { AppEvent, AppNode } from "./appTree";

type InputNode = Extract<AppNode, { type: "input" }>;
type Dispatch = (event: AppEvent) => void;

// Keep IME composition and the caret native. An older frame must never replace a later keystroke.
function TextInput({ node, edit, value }: { node: InputNode; edit: (s: string) => void; value: string }) {
  const composing = useRef(false);
  const [local, setLocal] = useState<string>();
  const Tag = node.multiline ? "textarea" : "input";
  return <label className="loom-app-input">{node.label}
    <Tag value={local ?? value} maxLength={2048} disabled={node.disabled} autoComplete="off"
      onCompositionStart={e => { composing.current = true; setLocal(e.currentTarget.value); }}
      onCompositionEnd={e => { composing.current = false; setLocal(undefined); edit(e.currentTarget.value); }}
      onChange={e => composing.current ? setLocal(e.currentTarget.value) : edit(e.currentTarget.value)} />
  </label>;
}

export function AppNodes({ nodes, draw, emit, pending }: {
  nodes: AppNode[]; draw: AppProps["draw"]; emit: Dispatch; pending: AppEvent[];
}) {
  const click = (id: string) => emit({ type: "click", id });
  function render(n: AppNode, index: number) {
    const key = n.type + ":" + ("id" in n && typeof n.id === "string" ? n.id : index);
    switch (n.type) {
      case "stack": case "grid": case "row":
        return <div key={key} className={"loom-app-" + n.type}>{n.children.map(render)}</div>;
      case "drawing": return <AppDrawing key={key} drawing={n} onSelect={click} />;
      case "metrics": return <Metrics key={key} items={n.items} />;
      case "text": case "table": case "line": case "bars":
        return <div key={key}>{draw([n])}</div>;
      case "button":
        return <Button key={key} small type="button" aria-pressed={n.selected} disabled={n.disabled}
          onClick={() => click(n.id)}>{n.label}</Button>;
    }
    const edit = (value: string | number | boolean) => emit({ type: "change", id: n.id, value });
    const latest = pending.findLast(e => e.type === "change" && e.id === n.id);
    const value = latest?.type === "change" && typeof latest.value === typeof n.value ? latest.value : n.value;
    switch (n.type) {
      case "input": return <TextInput key={key} node={n} edit={edit} value={String(value)} />;
      case "select": return <label key={key} className="loom-app-input">{n.label}
        <select disabled={n.disabled} value={String(value)} onChange={e => edit(e.currentTarget.value)}>
          {n.options.map(option => <option key={option}>{option}</option>)}
        </select>
      </label>;
      case "toggle": return <label key={key} className="loom-row">{n.label}
        <input type="checkbox" role="switch" checked={!!value} disabled={n.disabled} onChange={e => edit(e.currentTarget.checked)} />
      </label>;
      case "range": return <label key={key} className="loom-field">
        <span>{n.label}<b aria-hidden="true">{value}</b></span>
        <input type="range" min={n.min} max={n.max} step={n.step ?? 1} disabled={n.disabled}
          value={Number(value)} onChange={e => edit(e.currentTarget.valueAsNumber)}
          style={{ "--loom-at": 100 * (Number(value) - n.min) / (n.max - n.min) + "%" } as CSSProperties} />
      </label>;
    }
  }
  return <div className="loom-app-stack">{nodes.map(render)}</div>;
}
