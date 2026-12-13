import { Check, CircleAlert, Copy } from "lucide-react";
import { useState, useLayoutEffect, useRef, useImperativeHandle, type ComponentProps, type Ref } from "react";

type Action = ComponentProps<"button"> & { danger?: boolean };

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
    <div className="pop lg undo-note" role="status">
      <span className="ell">{label}</span>
      <button className="popup" onClick={onClick}>{action}</button>
    </div>
  );
}

type Layer = ComponentProps<"div"> & { motion?: boolean };

export function Popover({ motion, className = "", ...props }: Layer) {
  return <div className={`pop lg ${motion ? "m-pop" : ""} ${className}`} {...props} />;
}

// Keep the presence ref on the actual element so its exit transition still works.
export function useLayer<T extends HTMLElement>(ref: Ref<T> | undefined, hidden: boolean | string | undefined, menu = false) {
  const node = useRef<T>(null);
  useImperativeHandle(ref, () => node.current!);
  const opener = useRef(document.activeElement);
  useLayoutEffect(() => {
    const root = node.current;
    if (!root || hidden) return;
    const controls = () => Array.from(root.querySelectorAll<HTMLElement>(
      'button:enabled,input:enabled,select:enabled,textarea:enabled,[tabindex="0"]'
    )).filter(x => x.tabIndex >= 0 && x.getClientRects().length);
    if (!root.contains(document.activeElement)) (controls()[0] ?? root).focus({ preventScroll: true });
    const keys = (e: KeyboardEvent) => {
      const items = controls();
      if (!items.length) return;
      const i = items.indexOf(document.activeElement as HTMLElement);
      let next: number;
      if (menu && e.key === "ArrowDown") next = i + 1;
      else if (menu && e.key === "ArrowUp") next = i - 1;
      else if (menu && e.key === "Home") next = 0;
      else if (menu && e.key === "End") next = items.length - 1;
      else if (e.key === "Tab") next = i + (e.shiftKey ? -1 : 1);
      else return;
      e.preventDefault();
      e.stopPropagation();
      items[(next + items.length) % items.length]?.focus();
    };
    root.addEventListener("keydown", keys);
    return () => {
      root.removeEventListener("keydown", keys);
      if (opener.current instanceof HTMLElement && root.contains(document.activeElement)) opener.current.focus({ preventScroll: true });
    };
  }, [hidden, menu]);
  return node;
}

export function Menu({ ref, ...props }: Layer) {
  const node = useLayer(ref, props.hidden, true);
  return <Popover ref={node} role="menu" tabIndex={-1} {...props} />;
}

export function MenuItem({ danger, className = "", ...props }: Action) {
  return <button role="menuitem" className={`pi ${danger ? "danger" : ""} ${className}`} {...props} />;
}

function sheetClass(wide?: boolean, extra = "") {
  return `sheet lg m-sheet ${wide ? "wide" : ""} ${extra}`;
}

export function Sheet({ ref, wide, className, ...props }: ComponentProps<"div"> & { wide?: boolean }) {
  const node = useLayer(ref, props.hidden);
  return <div ref={node} tabIndex={-1} aria-modal className={sheetClass(wide, className)} {...props} />;
}

export function SheetForm({ ref, wide, className, ...props }: ComponentProps<"form"> & { wide?: boolean }) {
  const node = useLayer(ref, props.hidden);
  return <form ref={node} tabIndex={-1} aria-modal className={sheetClass(wide, className)} {...props} />;
}

export function CopyButton({ title, text }: { title: string; text: string | (() => Promise<string>) }) {
  const [result, setResult] = useState<"ok" | "error">();
  const copy = async () => {
    try {
      if (typeof text === "string") await navigator.clipboard.writeText(text);
      else {
        // WebKit needs the write to start during the user gesture.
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
