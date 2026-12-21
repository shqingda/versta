import { reducedMotion } from "@versta/ui";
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
  const [failed, setFailed] = useState(false);
  const [attempt, setAttempt] = useState(0);
  const previous = images.slice(0, index).findLastIndex(img => !!img.preview);
  const next = images.findIndex((img, i) => i > index && !!img.preview);
  const current = images[index];
  const closing = useRef(false);
  const picture = useRef<HTMLImageElement>(null);
  function thumbnail() {
    const image = picture.current;
    if (!image || reducedMotion()) return "none";
    const origin = Array.from(document.querySelectorAll<HTMLImageElement>(".sent-thumb, .source-row img"))
      .find(x => x.src === image.src && x.getClientRects().length);
    if (!origin) return "none";
    const from = origin.getBoundingClientRect();
    const to = image.getBoundingClientRect();
    if (!to.width || !to.height || from.bottom <= 0 || from.top >= innerHeight) return "none";
    return `translate(${from.x + from.width / 2 - to.x - to.width / 2}px, ${from.y + from.height / 2 - to.y - to.height / 2}px) scale(${Math.min(from.width / to.width, from.height / to.height)})`;
  }
  function enter() {
    if (closing.current) return;
    const transform = thumbnail();
    picture.current?.animate([{ transform, opacity: 0 }, { transform: "none", opacity: 1 }],
      { duration: transform === "none" ? 120 : 260, easing: "cubic-bezier(.2,.8,.2,1)" });
  }
  function close() {
    const image = picture.current;
    if (!image || closing.current) return;
    closing.current = true;
    const style = getComputedStyle(image);
    const start = { transform: style.transform, opacity: style.opacity };
    image.getAnimations().forEach(a => a.cancel());
    dialog.current?.setAttribute("data-closing", "");
    const exit = image.animate([start, { transform: thumbnail(), opacity: 0 }],
      { duration: reducedMotion() ? 100 : 180, fill: "forwards", easing: "ease-in" });
    void exit.finished.then(onClose, onClose);
  }
  const navigate = (target: number) => {
    if (target < 0 || closing.current) return;
    // Keep arrow keys working when the focused edge button disappears.
    dialog.current?.focus();
    setFailed(false);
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
      onCancel={event => { event.preventDefault(); close(); }}
      onClick={e => { if (e.target === e.currentTarget) close(); }}
      onKeyDown={e => {
        e.stopPropagation();
        if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
        e.preventDefault();
        const target = e.key === "ArrowLeft" ? previous : next;
        navigate(target);
      }}
    >
      <button type="button" className="close" aria-label={bi("关闭", "Close")} onClick={close}><X /></button>
      <AttachmentDownload key={index} file={current} />
      {previous >= 0 && (
        <button type="button" className="prev" aria-label={bi("上一张", "Previous image")} onClick={() => navigate(previous)}><ChevronLeft /></button>
      )}
      <img key={index + ":" + attempt} ref={picture} hidden={failed} onLoad={enter} onError={() => setFailed(true)}
        src={current.preview} alt={current.name} />
      {failed && <button type="button" className="image-retry" onClick={() => {
        setFailed(false);
        setAttempt(n => n + 1);
      }}>{bi("载入失败，点击重试", "Load failed. Retry")}</button>}
      {next >= 0 && (
        <button type="button" className="next" aria-label={bi("下一张", "Next image")} onClick={() => navigate(next)}><ChevronRight /></button>
      )}
    </dialog>
  );
}
