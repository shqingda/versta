import { useCallback, useMemo, useRef, useState, type ReactNode } from "react";
import type { FileDiff } from "../mygo";
import { bi } from "../prefs";
import { messages as t } from "../locales";
import { leavePageRoom } from "./pageRoom";

// Parse inertly. Even sandboxed frames can navigate themselves via links or refresh.
export function staticDocument(html: string) {
  const template = document.createElement("template");
  template.innerHTML = html;
  for (const node of template.content.querySelectorAll("*")) {
    if (node.namespaceURI !== "http://www.w3.org/1999/xhtml" ||
        /^(meta|base|link|script|iframe|object|embed|template|noscript|frame|frameset|title)$/i.test(node.localName)) {
      node.remove();
      continue;
    }
    for (const attr of [...node.attributes]) {
      if (/^(class|id|style|alt|width|height|colspan|rowspan|dir|lang|open|disabled|checked|type|value)$/.test(attr.name)) continue;
      if (node.localName === "img" && attr.name === "src" && /^data:image\/(png|jpeg|gif|webp);base64,/i.test(attr.value)) continue;
      node.removeAttribute(attr.name);
    }
  }
  return `<!doctype html><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'"><style>body{overflow-wrap:anywhere}img{max-width:100%}</style>` + template.innerHTML;
}

/** fill takes all the room of the file's panel; without it the preview is one part of a longer page. */
export function Preview({ image, html, title, fill }: { image?: string; html?: string; title: string; fill?: boolean }) {
  const [failed, setFailed] = useState<string>();
  const leave = useRef<() => void>(undefined);
  const frame = useCallback((el: HTMLIFrameElement | null) => { if (!el) leave.current?.(); }, []);
  const doc = useMemo(() => {
    try { return html == null ? undefined : staticDocument(html); }
    catch { return undefined; }
  }, [html]);
  const src = image || doc;
  if (!src || failed === src) return <p className="dnote">{bi("无法预览此版本", "Preview unavailable")}</p>;
  const error = () => setFailed(src);
  return image
    ? <img src={image} alt={title} onError={error} style={{ maxWidth: "100%", maxHeight: fill ? "100cqh" : "70vh", borderRadius: 8 }} />
    // Without allow-scripts nothing in the page runs. The same origin only lets leavePageRoom reach in.
    : <iframe ref={frame} sandbox="allow-same-origin" referrerPolicy="no-referrer" title={title} srcDoc={doc} onError={error}
        onLoad={(e) => {
          leave.current?.();
          leave.current = fill ? leavePageRoom(e.currentTarget) : undefined;
        }}
        className="page-preview" style={{ height: fill ? "100%" : "65vh" }} />;
}

export function DiffPreview({ diff, title, children }: { diff?: FileDiff; title: string; children: ReactNode }) {
  const [preview, setPreview] = useState<boolean>();
  if (!diff || !(diff.oldImage || diff.newImage || diff.oldHtml != null || diff.newHtml != null)) return children;
  const show = preview ?? !!(diff.oldImage || diff.newImage);
  return <>
    <button className="link" style={{ margin: 8 }} onClick={() => setPreview(!show)}>
      {show ? bi("显示差异", "Show diff") : t.markdownPreview()}
    </button>
    {show ? <div style={{ display: "flex", flexWrap: "wrap", gap: 8, padding: 8 }}>
      {(["old", "new"] as const).map(side => {
        if (diff.operation === (side === "old" ? "add" : "delete")) return null;
        const label = side === "old" ? bi("旧版本", "Before") : bi("新版本", "After");
        return <section key={side} style={{ flex: "1 1 260px", minWidth: 0 }}>
          <div className="l2">{label}</div>
          <Preview title={label + " " + title} image={side === "old" ? diff.oldImage : diff.newImage}
            html={side === "old" ? diff.oldHtml : diff.newHtml} />
        </section>;
      })}
    </div> : children}
  </>;
}
