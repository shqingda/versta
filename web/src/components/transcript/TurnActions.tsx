import { Check, Copy } from "lucide-react";
import { useState } from "react";
import { messages as t } from "../../locales";
import { type Item } from "../../mygo";
import { IconButton } from "@versta/ui";
import { RetryTurn } from "../RetryTurn";

/** 最后一条回复下方的复制、重试和结束时间。 */
export function TurnActions({ item }: { item: Item }) {
  const [copied, setCopied] = useState(false);
  const copy = () =>
    navigator.clipboard.writeText(item.text ?? "").then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  return (
    <div className="acts m-in">
      <IconButton title={t.copy()} aria-label={t.copy()} onClick={copy}>
        {copied ? <Check /> : <Copy />}
      </IconButton>
      <RetryTurn seq={item.turnSeq} icon />
      {item.detail && <span className="t">{item.detail}</span>}
    </div>
  );
}
