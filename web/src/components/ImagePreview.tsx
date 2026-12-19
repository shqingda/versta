import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { useLayoutEffect, useRef, useState } from "react";
import type { Attachment } from "../mygo";
import { AttachmentDownload } from "./AttachmentDownload";
import { bi } from "../prefs";

export function ImagePreview({ images, initial, onClose }: {
  images: Attachment[];
  initial: number;
  onClose: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [index, setIndex] = useState(initial);
  const previous = images.slice(0, index).findLastIndex(img => !!img.preview);
  const next = images.findIndex((img, i) => i > index && !!img.preview);
  const current = images[index];
  const navigate = (target: number) => {
    if (target < 0) return;
    // Keep arrow keys working when the focused edge button disappears.
    dialog.current?.focus();
    setIndex(target);
  };

  useLayoutEffect(() => {
    const el = dialog.current!;
    el.showModal();
    return () => el.close();
  }, []);

  return (
    <dialog
      ref={dialog}
      className="img-lightbox"
      aria-label={bi("图片预览", "Image preview")}
      onCancel={onClose}
      onClick={e => { if (e.target === e.currentTarget) onClose(); }}
      onKeyDown={e => {
        e.stopPropagation();
        if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
        e.preventDefault();
        const target = e.key === "ArrowLeft" ? previous : next;
        navigate(target);
      }}
    >
      <button type="button" className="close" aria-label={bi("关闭", "Close")} onClick={onClose}><X /></button>
      <AttachmentDownload key={index} file={current} />
      {previous >= 0 && (
        <button type="button" className="prev" aria-label={bi("上一张", "Previous image")} onClick={() => navigate(previous)}><ChevronLeft /></button>
      )}
      <img src={current.preview} alt={current.name} />
      {next >= 0 && (
        <button type="button" className="next" aria-label={bi("下一张", "Next image")} onClick={() => navigate(next)}><ChevronRight /></button>
      )}
    </dialog>
  );
}
