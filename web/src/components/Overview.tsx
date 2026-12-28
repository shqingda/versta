import type { State as ViewState } from "../state/snapshot";
import { itemAt } from "../state/stream";
import { useComposerActions } from "../composerActions";
import { AttachmentDownload, AttachmentIcon } from "./AttachmentDownload";
import { Blocks, Check, FileDiff, FileText, Folder, GitBranch, Plus, Square, SquareTerminal } from "lucide-react";
import { Clock, State, type Mark } from "./State";
import { messages as t } from "../locales";
import { useMemo, useState } from "react";
import { IconButton, Menu, MenuItem, usePresence } from "@versta/ui";
import { act } from "../actions";
import { useDismiss, useView } from "../hooks";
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

/** 没有项目、也没有后台任务和来源时，概览没有东西可列，框和按钮都不出现。 */
export function hasOverview({ current, composer, items }: Pick<ViewState, "current" | "composer" | "items">) {
  if (!current) return false;
  return !!(current.project || current.jobs?.length || current.older || composer?.attachments?.length)
    || items.order.some(id => {
      const item = itemAt(items, id);
      return item?.kind === "user_message" && !!(item.sentImages?.length || item.sentFiles?.length || item.files?.length);
    });
}

export function Contents() {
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
  const about = current.overview;
  const changes = about?.changes;
  return (
    <>
      {about && current.project && <>
        <h3>{bi("环境", "Environment")}</h3>
        <button className="source-row" title={about.folder} onClick={() => act(Versta.revealInFinder(current.cwd))}>
          <Folder />
          <span className="overview-name">{current.project}</span>
          <span className="ell overview-branch">{about.folder}</span>
        </button>
        <Branch key={current.id} busy={current.state !== "idle"} />
        {about.instructions.map(file => (
          <button className="source-row" key={file.path} title={file.path} onClick={() => act(Versta.openInstructions(file.path))}>
            <FileText />
            <span className="overview-name">{file.name}</span>
            {file.folder && <span className="ell overview-branch">{file.folder}</span>}
          </button>
        ))}
        {about.mcp.length > 0 && <h3>MCP</h3>}
        {about.mcp.map(server => (
          <button className="source-row" key={server.scope + server.name} title={server.target} onClick={() => act(Versta.openExtensions())}>
            <Blocks />
            <span className="ell">{server.name}</span>
            {server.tone && <span className={`overview-counts ell stat ${server.tone}`}>{server.failed ? bi("连接失败", "Connection failed") : server.status}</span>}
          </button>
        ))}
        <h3>{bi("更改", "Changes")}</h3>
        <button className="source-row" onClick={() => act(Versta.showInspector(true, about.scope))}>
          <FileDiff />
          {changes && <span className="ell">{bi(`${changes.files} 个文件`, changes.files === 1 ? "1 file" : `${changes.files} files`)}</span>}
          {changes ? <span className="overview-counts">
            <span className="add">+{changes.added}</span> <span className="del">−{changes.removed}</span>
          </span> : <span className="l2">{bi("暂无更改", "No changes")}</span>}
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
      {(sources.length > 0 || current.older) && <h3>{bi("来源", "Sources")}
        <IconButton title={bi("添加到输入框", "Attach to prompt")} onClick={() => composer()?.attachFiles()}><Plus /></IconButton>
      </h3>}
      <Sources key={current.id} sources={sources} />
      {current.older && <button className="source-row l2" onClick={() => act(Versta.loadOlder())}>{bi("加载更早的消息", "Load earlier messages")}</button>}
    </>
  );
}

/** 当前分支，点开可以切换。 */
function Branch({ busy }: { busy: boolean }) {
  const composer = useView(s => s.composer);
  const [open, setOpen] = useState(false);
  const menu = usePresence(open || null);
  useDismiss(open, () => setOpen(false));
  const name = composer?.branch;
  if (!name) return null;
  const names = composer.branches?.length ? composer.branches : [name];
  return (
    <div className="overview-pick">
      <button className="source-row" disabled={busy && !composer.fresh} aria-expanded={open} onPointerDown={e => e.stopPropagation()} onClick={() => setOpen(!open)}>
        <GitBranch />
        <span className="ell">{name}</span>
      </button>
      {menu.shown && <Menu motion className="menu" ref={menu.ref} hidden={menu.hidden} onPointerDown={e => e.stopPropagation()}>
        {names.map(b => (
          <MenuItem key={b} onClick={() => { setOpen(false); if (b !== name) act(Versta.checkout(b)); }}>
            <span className="ck">{b === name && <Check />}</span>
            <span className="ell">{b}</span>
          </MenuItem>
        ))}
      </Menu>}
    </div>
  );
}

function Sources({ sources }: { sources: Attachment[] }) {
  const [all, setAll] = useState(false);
  const [preview, setPreview] = useState<{ images: Attachment[]; initial: number }>();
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
