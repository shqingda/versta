import { AttachmentLine } from "../AttachmentDownload";
import { ImagePreview } from "../ImagePreview";
import { Check, Copy, Undo2 } from "lucide-react";
import { useState } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { type Item, Versta } from "../../mygo";
import { IconButton } from "@versta/ui";

/** 用户的提问，悬停时显示时间、复制和回退。 */
export function UserMessage({ item }: { item: Item }) {
  const [copied, setCopied] = useState(false);
  const [preview, setPreview] = useState<number | null>(null);
  const busy = useView((s) => !!s.composer?.busy);
  const copy = () => {
    navigator.clipboard
      .writeText(item.text ?? "")
      .then(() => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
      })
      .catch(() => {});
  };
  return (
    <div className="u m-in m-rise" data-prompt={item.id}>
      {!!item.sentImages?.length ? (
        <div className="sent-thumbs">
          {item.sentImages.map((img, i) =>
            img.preview ? (
              <button key={img.id || i} type="button" className="sent-thumb-btn" title={img.name} onClick={() => setPreview(i)}>
                <img className="sent-thumb" src={img.preview} alt={img.name} />
              </button>
            ) : (
              <AttachmentLine key={img.downloadKey || i} file={img} />
            )
          )}
        </div>
      ) : (item.images ?? 0) > 0 && <span className="img">🖼 × {item.images}</span>}
      {(item.text || !!item.files?.length) && (
        <div className="ubub">
          {item.text && <span data-message-text>{item.text}</span>}
          {item.files?.map((f, i) => <AttachmentLine key={item.sentFiles?.[i]?.downloadKey || i} file={item.sentFiles?.[i] ?? { id: String(i), name: f }} />)}
        </div>
      )}
      {preview !== null && item.sentImages?.[preview]?.preview && (
        <ImagePreview images={item.sentImages} initial={preview} onClose={() => setPreview(null)} />
      )}
      <div className="uacts">
        {item.detail && <span className="t">{item.detail}</span>}
        <IconButton type="button" title={t.copy()} aria-label={t.copy()} onClick={copy}>
          {copied ? <Check /> : <Copy />}
        </IconButton>
        {(item.turnSeq ?? 0) > 0 && (
          <IconButton type="button" title={t.rewind()} aria-label={t.rewind()} disabled={busy} onClick={() => act(Versta.rewindTurn(item.turnSeq!))}>
            <Undo2 />
          </IconButton>
        )}
      </div>
    </div>
  );
}
