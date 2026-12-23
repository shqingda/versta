import { FileText, Film, Image, X } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import type { ComposerView } from "../../mygo";

export function ComposerAttachments({
  images,
  disabled = false,
}: {
  images: NonNullable<ComposerView["attachments"]>;
  disabled?: boolean;
}) {
  if (!images.length) return null;
  return (
    <div className="atts">
      {images.map((a) => (
        <span key={a.id} className="att m-in">
          {a.preview ? <img className="att-thumb" src={a.preview} alt={a.name} /> : a.kind === "file" ? <FileText /> : a.kind === "video" ? <Film /> : <Image />}
          <span className="ell">{a.name}</span>
          <button
            title={t.detach(a.name)}
            aria-label={t.detach(a.name)}
            disabled={disabled}
            onClick={() => act(Versta.detach(a.id))}
          >
            <X />
          </button>
        </span>
      ))}
    </div>
  );
}
