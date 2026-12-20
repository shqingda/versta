import { itemAt } from "../../state/stream";
import { useComposerActions } from "../../composerActions";
import { AttachmentDownload, AttachmentIcon } from "../AttachmentDownload";
import { GitBranch, Plus, X } from "lucide-react";
import { useContext, useMemo, useState } from "react";
import { IconButton } from "@versta/ui";
import { act } from "../../actions";
import { PanelContent, useView } from "../../hooks";
import { type Attachment, Versta } from "../../mygo";
import { bi } from "../../prefs";
import { ImagePreview } from "../ImagePreview";

export function Summary() {
  const current = useView(s => s.current);
  const composer = useComposerActions(current?.id);
  const items = useView(s => s.items);
  const draft = useView(s => s.composer?.attachments);
  const insp = useContext(PanelContent)?.inspector;
  const sources = useMemo(() => {
    const list: Attachment[] = [...(draft ?? [])];
    if (!items) return list;
    for (let i = items.order.length - 1; i >= 0; i--) {
      const item = itemAt(items, items.order[i]!);
      if (item?.kind !== "user_message") continue;
      if (item.sentImages) list.push(...item.sentImages);
      if (item.sentFiles) list.push(...item.sentFiles);
      else item.files?.forEach((name, n) => list.push({ id: item.id + "-" + n, name, kind: "file" }));
    }
    return list;
  }, [items, draft]);
  if (!current || !insp) return null;
  const counts = current.changes ?? insp;
  const status = !current.changes && insp.loading ? "…"
    : !current.changes && insp.error ? bi("读取失败", "Unavailable")
    : !counts.files && !counts.added && !counts.removed ? bi("暂无更改", "No changes")
    : "";
  return (
    <div className="session-summary">
      <div className="summary-head">
        {bi("摘要", "Summary")}
        <IconButton title={bi("关闭", "Close")} onClick={() => act(Versta.showInspector(false, ""))}><X /></IconButton>
      </div>
      {current.project && <>
        <h3>{bi("更改", "Changes")}</h3>
        <button className="source-row" onClick={() => act(Versta.showInspector(true, "session"))}>
          <GitBranch />
          <span className="ell grow">{[current.project, insp.branch].filter(Boolean).join(" · ")}</span>
          {status ? <span className="summary-status">{status}</span> : <>
            <span className="add">+{counts.added}</span>
            <span className="del">−{counts.removed}</span>
          </>}
        </button>
      </>}
      <h3>{bi("来源", "Sources")}
        <IconButton title={bi("添加到输入框", "Attach to prompt")} onClick={() => composer()?.attachFiles()}><Plus /></IconButton>
      </h3>
      <Sources key={current.id} sources={sources} />
      {current.older && <button className="source-row l2" onClick={() => act(Versta.loadOlder())}>{bi("加载更早的消息", "Load earlier messages")}</button>}
    </div>
  );
}

function Sources({ sources }: { sources: Attachment[] }) {
  const [all, setAll] = useState(false);
  const [preview, setPreview] = useState<{ images: Attachment[]; initial: number }>();
  if (!sources.length) return <p className="l2">{bi("暂无附件", "No attachments yet")}</p>;
  return <>
    {(all ? sources : sources.slice(0, 5)).map((source, i) => (
      <div className="summary-source" key={source.downloadKey || source.id + i}>
        <button className="source-row" title={source.name} disabled={!source.preview}
          onClick={() => setPreview({ images: sources, initial: i })}>
          {source.preview ? <img src={source.preview} alt="" /> : <AttachmentIcon file={source} />}
          <span className="ell">{source.name}</span>
        </button>
        <AttachmentDownload file={source} />
      </div>
    ))}
    {sources.length > 5 && <button className="source-row l2" onClick={() => setAll(!all)}>
      {all ? bi("收起", "Show less") : bi(`查看全部 (${sources.length})`, `Show all (${sources.length})`)}
    </button>}
    {preview && <ImagePreview {...preview} onClose={() => setPreview(undefined)} />}
  </>;
}
