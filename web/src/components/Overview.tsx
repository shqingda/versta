import { itemAt } from "../state/stream";
import { useComposerActions } from "../composerActions";
import { AttachmentDownload, AttachmentIcon } from "./AttachmentDownload";
import { GitBranch, Plus, Square, SquareTerminal } from "lucide-react";
import { Clock, State, type Mark } from "./State";
import { messages as t } from "../locales";
import { useMemo, useState } from "react";
import { IconButton, usePresence } from "@versta/ui";
import { act } from "../actions";
import { useView } from "../hooks";
import { type Attachment, Versta } from "../mygo";
import { bi } from "../prefs";
import { ImagePreview } from "./ImagePreview";

/** 概览在宽窗口里是右边固定的一栏，放不下时是浮在对话右上角的卡片。与右侧面板互不相干。 */
export function Overview({ open }: { open: boolean }) {
  const panel = usePresence(open || null);
  if (!panel.shown) return null;
  return (
    <aside className="overview" aria-label={bi("概览", "Overview")} ref={panel.ref} inert={panel.hidden} data-leaving={panel.hidden || undefined}>
      <Contents />
    </aside>
  );
}

function Contents() {
  const current = useView(s => s.current);
  const composer = useComposerActions(current?.id);
  const items = useView(s => s.items);
  const draft = useView(s => s.composer?.attachments);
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
  if (!current) return null;
  const changes = current.changes;
  return (
    <>
      {current.project && <>
        <h3>{bi("更改", "Changes")}</h3>
        <button className="source-row" onClick={() => act(Versta.showInspector(true, "session"))}>
          <GitBranch />
          <span className="ell">{current.project}</span>
          {current.branch && <span className="ell overview-branch">{current.branch}</span>}
          {changes ? <span className="overview-counts">
            <span className="add">+{changes.added}</span> <span className="del">−{changes.removed}</span>
          </span> : <span className="overview-counts">{bi("暂无更改", "No changes")}</span>}
        </button>
      </>}
      {!!current.jobs?.length && <>
        <h3>{t.background()}</h3>
        {current.jobs.map(j => (
          <div className="job" key={j.id}>
            <div className="source-row" title={j.command}>
              {j.state === "run" ? <SquareTerminal /> : <State mark={j.state as Mark} />}
              <span className="job-text">
                <code className="ell">{j.command}</code>
                {j.note && <span className="ell">{j.note}</span>}
              </span>
              {j.since ? <Clock since={j.since} className="overview-counts tnum" /> : j.took && <span className="overview-counts tnum">{j.took}</span>}
            </div>
            {j.state === "run" && <IconButton title={t.stopAction()} onClick={() => act(Versta.stopJob(current.id, j.id))}><Square /></IconButton>}
          </div>
        ))}
      </>}
      <h3>{bi("来源", "Sources")}
        <IconButton title={bi("添加到输入框", "Attach to prompt")} onClick={() => composer()?.attachFiles()}><Plus /></IconButton>
      </h3>
      <Sources key={current.id} sources={sources} />
      {current.older && <button className="source-row l2" onClick={() => act(Versta.loadOlder())}>{bi("加载更早的消息", "Load earlier messages")}</button>}
    </>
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
