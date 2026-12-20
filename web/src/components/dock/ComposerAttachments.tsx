import { FileText, Image, X } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import type { ComposerView } from "../../mygo";

export function ComposerAttachments({ images }: { images: NonNullable<ComposerView["attachments"]> }) {
  if (!images.length) return null;
  return (
    <div className="atts">
      {images.map((a) => (
        <span key={a.id} className="att m-in">
          {a.preview ? <img className="att-thumb" src={a.preview} alt={a.name} /> : a.kind === "file" ? <FileText /> : <Image />}
          <span className="ell">{a.name}</span>
          <button title={t.detach(a.name)} aria-label={t.detach(a.name)} onClick={() => act(Versta.detach(a.id))}>
            <X />
          </button>
        </span>
      ))}
    </div>
  );
}
