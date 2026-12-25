import { type SyntheticEvent, useMemo, useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { typed } from "../../answering";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { renderComposerHighlights } from "./ComposerHighlights";

type InputProps = {
  area: React.RefObject<HTMLTextAreaElement | null>;
  text: string;
  placeholder?: string;
  canSend: boolean;
  canEdit: boolean;
  failed?: boolean;
  stacked: boolean;
  expanded: boolean;
  setText: (value: string) => void;
  setCursor: (position: number) => void;
  reopen: () => void;
  dismiss: () => void;
  attachImages: (files: File[]) => void;
  onAttachBlocked?: (reason: "offline" | "failed") => void;
  onKeyDown: React.KeyboardEventHandler<HTMLTextAreaElement>;
};

export function ComposerInput({
  area, text, placeholder, canSend, canEdit, failed = false, stacked, expanded,
  setText, setCursor, reopen, dismiss, attachImages, onAttachBlocked, onKeyDown,
}: InputProps) {
  const hlRef = useRef<HTMLDivElement>(null);

  // 高亮层不接收鼠标事件，按每行的实际范围判断，保留 textarea 的拖选和滚动。
  const fileAt = (x: number, y: number): string | undefined => {
    for (const span of hlRef.current?.querySelectorAll<HTMLElement>("[data-file]") ?? []) {
      const path = span.dataset.file;
      if (path && Array.from(span.getClientRects()).some((r) => x >= r.left && x < r.right && y >= r.top && y < r.bottom)) return path;
    }
    return undefined;
  };
  const [ime, setIme] = useState(false);

  const syncScroll = () => {
    if (hlRef.current && area.current) {
      hlRef.current.scrollTop = area.current.scrollTop;
    }
  };

  useLayoutEffect(syncScroll, [text, stacked, expanded]);
  const highlights = useMemo(() => renderComposerHighlights(text), [text]);
  const syncCursor = (e: SyntheticEvent<HTMLTextAreaElement>) => setCursor(e.currentTarget.selectionStart ?? e.currentTarget.value.length);
  return (
    <div className={`composer-field ${text && !ime ? "hl-on" : ""}`}>
      <div className="composer-hl" ref={hlRef} aria-hidden="true">
        {highlights}
      </div>
      <textarea
        ref={area}
        rows={1}
        value={text}
        aria-label={placeholder || t.composerPlaceholder()}
        placeholder={placeholder}
        disabled={!canEdit}
        onChange={(e) => {
          const val = e.target.value;
          const pos = e.target.selectionStart;
          typed();
          setText(val);
          setCursor(typeof pos === "number" && (pos > 0 || val.length === 0) ? pos : val.length);
          reopen();
        }}
        onClick={(e) => {
          const input = e.currentTarget;
          if (ime || e.detail !== 1 || input.selectionStart !== input.selectionEnd) return;
          const path = fileAt(e.clientX, e.clientY);
          if (path) {
            dismiss();
            act(Versta.showInspectorTab("files").then(() => Versta.pickFile(path)));
          }
        }}
        onMouseMove={(e) => {
          // 落在可点开的 @引用上显示手形；按住拖选时保持文本光标。
          const over = !ime && e.buttons === 0 && fileAt(e.clientX, e.clientY) !== undefined;
          e.currentTarget.classList.toggle("over-ref", over);
        }}
        onMouseLeave={(e) => e.currentTarget.classList.remove("over-ref")}
        onPaste={(e) => {
          const files = [...e.clipboardData.files];
          if (!files.length) return;
          e.preventDefault();
          if (failed) {
            onAttachBlocked?.("failed");
            return;
          }
          if (!canSend) {
            onAttachBlocked?.("offline");
            return;
          }
          attachImages(files);
        }}
        onScroll={syncScroll}
        onSelect={syncCursor}
        onKeyUp={syncCursor}
        onCompositionStart={() => setIme(true)}
        onCompositionEnd={(e) => {
          setIme(false);
          syncCursor(e);
        }}
        onKeyDown={onKeyDown}
      />
    </div>
  );
}
