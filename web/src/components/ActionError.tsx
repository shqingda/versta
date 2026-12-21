import { failure } from "../errors";
import { onFailure } from "../actions";
import { useEffect, useState } from "react";
import { SheetPresence, Button, CopyButton, Sheet } from "@versta/ui";
import { messages as t } from "../locales";
import { bi } from "../prefs";

// Go clears app.error on the next successful action, even a background draft save.
// Retain a readable record locally, without changing Go's connection state.
export function ActionError({ message }: { message?: string }) {
  const issue = message ? failure(message) : undefined;
  message = issue?.message;
  const [seen, setSeen] = useState(message);
  const [last, setLast] = useState(message);
  const [details, setDetails] = useState("");
  if (seen !== message) {
    setSeen(message);
    if (message) setLast(message);
  }
  useEffect(() => onFailure(setLast), []);
  const hint = issue?.kind === "uncertain" ? bi("结果未知，请先核对", "Outcome unknown. Check before retrying.")
    : issue?.kind === "permission" ? bi("权限不足", "Permission denied")
    : issue?.kind === "connection" ? bi("连接失败", "Connection failed") : "";
  return <>
    {last && <button className={message ? "err ell" : "l2 ell"} title={last} onClick={() => setDetails(last)}>
      {hint || message || bi("上次错误", "Last error")}
    </button>}
    <SheetPresence>{details && <Sheet onDismiss={() => setDetails("")} aria-label={bi("错误详情", "Error details")}>
      <h3>{bi("错误详情", "Error details")}</h3>
      <div className="failure-detail sel">{details}</div>
      <div className="sbtns">
        <CopyButton title={t.copy()} text={details} />
        <Button onClick={() => { setDetails(""); if (details === last) setLast(undefined); }}>
          {bi("知道了", "Dismiss")}
        </Button>
      </div>
    </Sheet>}</SheetPresence>
  </>;
}
