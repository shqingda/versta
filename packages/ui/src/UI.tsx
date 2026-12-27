import { Check, CircleAlert, Copy } from "lucide-react";
import { useState, type ComponentProps } from "react";

export type Action = ComponentProps<"button"> & { danger?: boolean };

export function Button({ small, primary, danger, className = "", ...props }: Action & { small?: boolean; primary?: boolean }) {
  return <button className={`cbtn ${small ? "sm" : ""} ${danger ? "danger" : primary ? "pri" : ""} ${className}`} {...props} />;
}

export function IconButton({ className = "", ...props }: ComponentProps<"button">) {
  return <button className={`ib ${className}`} {...props} />;
}

export function Field({ small, className = "", ...props }: ComponentProps<"input"> & { small?: boolean }) {
  return <input className={`tf ${small ? "sm" : ""} ${className}`} {...props} />;
}

/** UndoNote offers for a moment to take back what was just done. */
export function UndoNote({ label, action, onClick }: { label: string; action: string; onClick: () => void }) {
  return (
    <div className="pop raised undo-note" role="status">
      <span className="ell">{label}</span>
      <button className="popup" onClick={onClick}>{action}</button>
    </div>
  );
}

export function CopyButton({ title, text }: { title: string; text: string | (() => Promise<string>) }) {
  const [result, setResult] = useState<"ok" | "error">();
  const copy = async () => {
    try {
      if (typeof text === "string") await navigator.clipboard.writeText(text);
      else {
        // WebKit 要求在用户点击时发起写入，异步内容用 Promise 传给剪贴板。
        const data = text().then(value => new Blob([value], { type: "text/plain" }));
        await navigator.clipboard.write([new ClipboardItem({ "text/plain": data })]);
      }
      setResult("ok");
    } catch { setResult("error"); }
    setTimeout(() => setResult(undefined), 1500);
  };
  return <IconButton title={title} aria-label={title} onClick={copy}>
    {result === "ok" ? <Check /> : result === "error" ? <CircleAlert /> : <Copy />}
  </IconButton>;
}
