import { RunningIndicator } from "../State";
import { ChevronDown } from "lucide-react";
import { useState } from "react";
import { messages as t } from "../../locales";
import { type Item } from "../../mygo";

export function Thought({ item }: { item: Item }) {
  const [open, setOpen] = useState(false);
  const [mounted, setMounted] = useState(false);
  return (
    <div className="m-in">
      <button className={`disc ${open ? "" : "shut"}`} onClick={() => { setMounted(true); setOpen(!open); }} aria-expanded={open}>
        <ChevronDown />
        {item.streaming ? <RunningIndicator /> : null}
        {item.streaming ? t.thinkingNow() : item.detail ? t.thoughtFor(item.detail) : t.thinking()}
      </button>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>{mounted && <div className="thought">{item.text}</div>}</div>
      </div>
    </div>
  );
}
