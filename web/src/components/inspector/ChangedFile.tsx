import { composing } from "../../keys";
import { ChevronDown, RotateCcw, RotateCw } from "lucide-react";
import { memo, useEffect, useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type ChangedFile as FileChange, Versta } from "../../mygo";
import { CopyButton, Field, IconButton } from "@versta/ui";
import { Review, SplitDiff, Unified } from "./ReviewDiff";
import { useNear } from "./useNear";

/**
 * 一个改动过的文件。滚动到附近时才向 Go 要差异并绘制，离远了只留一块等高的空白，
 * 所以几千个文件也能顺畅滚动。
 */
export const ChangedFile = memo(function ChangedFile({ file, split, scope, collapsed, expandRev, read, onDiscard, onContextMenu }: {
  collapsed: boolean; expandRev?: number; file: FileChange; split: boolean; scope: string; read: number;
  onDiscard: (path: string) => void;
  onContextMenu?: (e: React.MouseEvent, path: string) => void;
}) {
  const [open, setOpen] = useState(!collapsed);
  useEffect(() => {
    if (expandRev) setOpen(true);
  }, [expandRev]);
  const [line, setLine] = useState<{ side: string; n: number }>();
  const block = useRef<HTMLDivElement>(null);
  const body = useRef<HTMLDivElement>(null);
  const near = useNear(block);
  const height = useRef(0);
  // 重新读取期间先显示上一次的差异，避免闪成空白。
  const last = useRef(file.diff);
  if (file.diff) last.current = file.diff;
  const diff = last.current;
  const missing = open && near && !file.diff;
  useEffect(() => {
    if (!missing) return;
    // 快速滚过的文件不用读。
    const ask = setTimeout(() => act(Versta.readDiff(file.id)), 80);
    return () => clearTimeout(ask);
  }, [missing, read, file.id]);
  // 打开过的文件，收起动画播放时差异还要在。
  const opened = useRef(open);
  opened.current ||= open;
  const draw = opened.current && (near || !!line);
  useLayoutEffect(() => { if (draw && open && body.current) return () => { height.current = body.current?.offsetHeight || height.current; }; });
  return (
    <div className={`fileblk ${file.reverted ? "reverted" : ""}`} data-file-id={file.id} ref={block}>
      <div className="fh" onContextMenu={(e) => onContextMenu?.(e, file.path)}>
        {scope === "uncommitted" && (
          file.staged ? <span className="l2">{t.stagedKept()}</span> :
          <input type="checkbox" aria-label={t.commit() + " " + file.path} checked={!file.excluded && !file.skipped?.length}
            ref={el => { if (el) el.indeterminate = !!file.skipped?.length; }}
            onChange={(e) => act(Versta.selectCommitFile(file.abs, e.currentTarget.checked))} />
        )}
        <button className={`disc ${open ? "" : "shut"}`} style={{ margin: 0 }} aria-label={file.path} onClick={() => setOpen(!open)} aria-expanded={open}>
          <ChevronDown />
        </button>
        <button className="mono grow ell" onClick={() => setOpen(!open)}>
          {file.path}
        </button>
        <CopyButton title={t.copyPath()} text={file.path} />
        {!file.binary && <>
          <span className="add">+{file.added}</span>
          <span className="del">−{file.removed}</span>
        </>}
        {scope === "uncommitted" && (
          <IconButton title={t.revertFile()} onClick={() => onDiscard(file.abs)}>
            <RotateCcw />
          </IconButton>
        )}
        {file.turnSeq ? (
          <IconButton

            title={file.reverted ? t.redoFile() : t.revertFile()}
            onClick={() => act(Versta.revertFile(file.turnSeq!, file.abs, !!file.reverted))}
          >
            {file.reverted ? <RotateCw /> : <RotateCcw />}
          </IconButton>
        ) : null}
      </div>
      <div className={`m-fold ${open ? "" : "shut"}`} inert={!open || undefined}>
        <div>
          {draw ? <div ref={body}>
            {line && <Field key={line.side + line.n} autoFocus placeholder={line.n + " · " + t.remarkPlaceholder()}
              onKeyDown={e => {
                if (composing(e.nativeEvent)) return;
                if (e.key === "Escape") setLine(undefined);
                if (e.key === "Enter" && e.currentTarget.value.trim()) {
                  act(Versta.reviewLine(file.id, line.side, line.n, e.currentTarget.value));
                  setLine(undefined);
                }
              }} />}
            <Review.Provider value={{ file, comment: (side, n) => setLine({ side, n }) }}>
              {!diff ? <div className="dl l3"><span className="spin" /></div>
                : diff.note ? <div className="dnote">{diff.note}</div>
                : split ? <SplitDiff diff={diff} /> : <Unified diff={diff} />}
              {!!diff?.truncated && <div className="dnote">{t.moreLines(diff.truncated)}</div>}
            </Review.Provider>
          </div> : open && <div style={{ height: height.current || 26 }} />}
        </div>
      </div>
    </div>
  );
});
