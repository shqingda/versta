import { useEffect, useMemo, useState } from "react";
import { Ellipsis, FileCode2 } from "lucide-react";
import { Button, IconButton, Menu, MenuItem, usePresence } from "@versta/ui";
import { act } from "../../actions";
import { useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { type Item, type PagePreview, Versta } from "../../mygo";
import { bi } from "../../prefs";
import { staticDocument } from "../Preview";

/** PreviewCard is an HTML page a turn wrote, to open beside the session. */
export function PreviewCard({ item }: { item: Item }) {
  const session = useView((s) => s.current?.id) ?? "";
  const path = item.text ?? "";
  const [page, setPage] = useState<PagePreview | null>();
  useEffect(() => {
    let live = true;
    if (session) Versta.pagePreview(session, path).then((p) => { if (live) setPage(p); }, () => { if (live) setPage(null); });
    return () => { live = false; };
  }, [session, path, item.detail]);
  const [menu, setMenu] = useState(false);
  const shown = usePresence(menu ? true : null);
  useDismiss(menu, () => setMenu(false));
  if (page === null) return null; // the file is gone
  const open = () => act(Versta.openPage(session, path));
  const pick = (f: () => Promise<unknown>) => () => { setMenu(false); act(f()); };
  return (
    <div className="page-card m-in">
      <button className="page-thumb" onClick={open} tabIndex={-1} aria-hidden="true"><Thumb page={page} /></button>
      <button className="page-name" onClick={open} title={path}>
        <strong className="ell">{page?.title ?? path}</strong>
        <span className="ell l2">{path}</span>
      </button>
      <Button small onClick={open}>{t.open()}</Button>
      <span className="more-menu" onPointerDown={(e) => e.stopPropagation()}>
        <IconButton title={t.moreBrowser()} aria-haspopup="menu" aria-expanded={menu} onClick={() => setMenu(!menu)}><Ellipsis /></IconButton>
        {shown.shown && (
          <Menu motion className="menu" ref={shown.ref} hidden={shown.hidden}>
            <MenuItem onClick={pick(() => Versta.openFileLink(path, 0))}>{bi("在文件页查看", "Open in Files")}</MenuItem>
            <MenuItem onClick={pick(() => Versta.openPageOutside(session, path))}>{t.openOutside()}</MenuItem>
            <MenuItem onClick={pick(() => Versta.openFileInEditor(path))}>{t.revealInEditor()}</MenuItem>
          </Menu>
        )}
      </span>
    </div>
  );
}

/** Thumb is how the page looked when it last ran, or as it is without its scripts. */
function Thumb({ page }: { page?: PagePreview | null }) {
  const html = page?.html;
  const doc = useMemo(() => (html ? drawn(html) : undefined), [html]);
  if (page?.shot) return <img src={page.shot} alt="" />;
  if (doc) return <iframe sandbox="" srcDoc={doc} tabIndex={-1} title="" referrerPolicy="no-referrer" />;
  return page ? <FileCode2 /> : null;
}

/** drawn is the page to show without its scripts; none when they draw all of it. */
export function drawn(html: string) {
  let doc: string;
  try { doc = staticDocument(html); } catch { return undefined; }
  const it = document.createElement("template");
  it.innerHTML = doc;
  it.content.querySelectorAll("style").forEach((el) => el.remove());
  return it.content.textContent?.trim() || it.content.querySelector("img") ? doc : undefined;
}
