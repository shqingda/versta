import { ChevronDown, ExternalLink, RotateCcw, RotateCw } from "lucide-react";
import { memo, useEffect, useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type ChangedFile as FileChange, Versta } from "../../mygo";
import { IconButton } from "@versta/ui";
import { ReplyBoundary } from "../ReplyBoundary";
import { Review, SplitDiff, Unified } from "./ReviewDiff";
import { DiffPreview } from "../Preview";
import { bi } from "../../prefs";
import { splitPath } from "./FileIcon";
import { useNear } from "./useNear";

/**
 * 一个改动过的文件。滚动到附近时才向 Go 要差异并绘制，离远了只留一块等高的空白，
 * 所以几千个文件也能顺畅滚动。
 */
export const ChangedFile = memo(function ChangedFile({ file, split, scope, collapsed, expandRev, first, read, onDiscard, onContextMenu }: {
  first?: boolean; collapsed: boolean; expandRev?: number; file: FileChange; split: boolean; scope: string; read: number;
  onDiscard: (path: string) => void;
  onContextMenu?: (e: React.MouseEvent, path: string) => void;
}) {
  const [name, dir] = splitPath(file.path);
  const requested = useRef(false);
  const [open, setOpen] = useState(!collapsed);
  useEffect(() => {
    if (expandRev) { requested.current = true; setOpen(true); }
  }, [expandRev]);
  const [line, setLine] = useState<{ side: string; n: number; draft?: string }>();
  const block = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const near = useNear(block);
  const height = useRef(0);
  // Only display the current revision. A stale image can be large and misleading.
  const diff = file.diff;
  const [failure, setFailure] = useState<"timeout" | "failed">();
  const [retry, setRetry] = useState(0);
  const missing = open && near && !file.diff;
  useEffect(() => {
    setFailure(undefined);
    if (!missing) return;
    // Show the first file and explicit selections immediately. Keep the
    // scroll delay for files merely passing through the viewport.
    let active = true;
    const slow = setTimeout(() => setFailure("timeout"), 10000);
    const ask = () => {
      Versta.readDiff(file.id).catch(() => {
        clearTimeout(slow);
        if (active) setFailure("failed");
      });
    };
    const delay = first || requested.current ? 0 : 80;
    requested.current = false;
    const timer = setTimeout(ask, delay);
    return () => { active = false; clearTimeout(timer); clearTimeout(slow); };
  }, [missing, read, file.id, retry, first]);
  // 打开过的文件，收起动画播放时差异还要在。
  const opened = useRef(open);
  opened.current ||= open;
  const draw = opened.current && (near || !!line);
  useLayoutEffect(() => { if (draw && open && body.current) return () => { height.current = body.current?.offsetHeight || height.current; }; });
  return (
    <div className={`fileblk ${file.reverted ? "reverted" : ""}`} data-file-id={file.id} ref={block}>
      <div className={`fh ${file.excluded ? "off" : ""}`} onContextMenu={(e) => onContextMenu?.(e, file.path)}>
        {scope === "uncommitted" && (
          file.staged ? <span className="l2">{t.stagedKept()}</span> :
          <input type="checkbox" aria-label={t.commit() + " " + file.path} checked={!file.excluded && !file.skipped?.length}
            ref={el => { if (el) el.indeterminate = !!file.skipped?.length; }}
            onChange={(e) => act(Versta.selectCommitFile(file.abs, e.currentTarget.checked))} />
        )}
        <button className="name" title={file.path} onClick={() => { requested.current = !open; setOpen(!open); }} aria-expanded={open}>
          <b className="ell">{name}</b>
          {dir && <span className="ell l2">{dir}</span>}
        </button>
        <span className="fh-acts">
          {!file.path.startsWith("/") && <IconButton title={t.openFile()} onClick={() => act(Versta.pickFile(file.path))}><ExternalLink /></IconButton>}
          {scope === "uncommitted" && <IconButton title={t.revertFile()} onClick={() => onDiscard(file.abs)}><RotateCcw /></IconButton>}
          {file.turnSeq ? (
            <IconButton title={file.reverted ? t.redoFile() : t.revertFile()} onClick={() => act(Versta.revertFile(file.turnSeq!, file.abs, !!file.reverted))}>
              {file.reverted ? <RotateCw /> : <RotateCcw />}
            </IconButton>
          ) : null}
        </span>
        {!file.binary && <span className="pnum"><span className="add">+{file.added}</span><span className="del">−{file.removed}</span></span>}
        <button className={`tw ${open ? "" : "shut"}`} tabIndex={-1} aria-hidden onClick={() => { requested.current = !open; setOpen(!open); }}><ChevronDown /></button>
      </div>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>
          {draw ? <div ref={body}>
            <ReplyBoundary key={read}>
            <Review.Provider value={{
              file, line,
              comment: (side, n) => setLine({ side, n }),
              remember: (draft) => setLine((prev) => prev && { ...prev, draft }),
              close: () => setLine(undefined),
            }}>
              <DiffPreview diff={file.diff} title={file.path}>
              {failure && missing && <button className="link" onClick={() => { requested.current = true; setRetry(n => n + 1); }}>
                {failure === "timeout" ? bi("差异加载超时，重试", "Diff timed out. Retry")
                  : bi("无法读取差异，重试", "Could not load diff. Retry")}
              </button>}
              {!diff ? !failure && <div className="dl l3"><span className="spin" /></div>
                : diff.note ? <div className="dnote">{diff.note}</div>
                : split ? <SplitDiff diff={diff} /> : <Unified diff={diff} />}
              {!!diff?.truncated && <div className="dnote">{t.moreLines(diff.truncated)}</div>}
            </DiffPreview>
            </Review.Provider>
            </ReplyBoundary>
          </div> : open && <div style={{ height: height.current || 26 }} />}
        </div>
      </div>
    </div>
  );
});
