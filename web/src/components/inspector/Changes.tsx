import { ArrowUpFromLine, FileDiff } from "lucide-react";
import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Button } from "@versta/ui";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import { FormBones } from "../Bones";
import { ChangedFile } from "./ChangedFile";
import { CommitFooter } from "./CommitFooter";
import { Discard } from "./Discard";
import { FileContextMenu, type FileContextTarget } from "./FileContextMenu";
import { useNear } from "./useNear";
import { batch, useChangesNavigation } from "./useChangesNavigation";
import { RevisionActions } from "./RevisionActions";
import { PullRequestActions } from "./PullRequestActions";
import { ChangesReview } from "./ChangesReview";
import { ChangesFileList } from "./ChangesFileList";
import { ChangesToolbar } from "./ChangesToolbar";

/** 超过这个文件数时默认只展开首个文件，避免大变更集同时渲染所有 diff 占满内存。 */
const largeSetThreshold = 15;

/** 改动页：选择对比范围、逐个文件审查、给行写意见，底部是提交。 */
export function Changes() {
  const insp = useContext(PanelContent)?.inspector;
  const [fold, setFold] = useState({ all: false, rev: 0 });
  const [split, setSplit] = useState(false);
  const [discard, setDiscard] = useState({ path: "", open: false });
  const ask = useCallback((path: string) => setDiscard({ path, open: true }), []);
  const [showRevision, setShowRevision] = useState(false);
  const [listOverride, setListOverride] = useState<boolean | null>(null);
  const [ctx, setCtx] = useState<FileContextTarget | null>(null);
  useDismiss(!!ctx, () => setCtx(null));
  const maximized = !!insp?.maximized;
  useEffect(() => {
    setListOverride(null);
  }, [maximized]);
  const openMenu = useCallback((e: React.MouseEvent, path: string) => {
    e.preventDefault();
    e.stopPropagation();
    setCtx({ x: e.clientX, y: e.clientY, path });
  }, []);
  const navigation = useChangesNavigation();
  const { files, totals, drawn, setDrawn, expandTarget, filesRef } = navigation;
  // The composer stands on what is under the diff, over a maximized pane.
  const shown = !!insp;
  useLayoutEffect(() => {
    const list = filesRef.current;
    const win = list?.closest<HTMLElement>(".win");
    if (!list || !win || !maximized) return;
    const main = list.parentElement!, body = main.parentElement!;
    const place = () => {
      win.style.setProperty("--tuck-bottom", main.offsetHeight - list.offsetTop - list.offsetHeight + "px");
      win.style.setProperty("--tuck-right", body.offsetWidth - main.offsetWidth + "px");
    };
    place();
    const size = new ResizeObserver(place);
    for (const el of [list, main, body]) size.observe(el);
    return () => {
      size.disconnect();
      win.style.removeProperty("--tuck-bottom");
      win.style.removeProperty("--tuck-right");
    };
  }, [maximized, shown, filesRef]);
  if (!insp) return null;
  const missingJump = insp.jumpPath && !insp.loading && !files.some(f =>
    (!insp.jumpTurn || f.turnSeq === insp.jumpTurn) && (f.path === insp.jumpPath || f.abs === insp.jumpPath));
  const largeSet = files.length > largeSetThreshold;
  const showList = files.length > 0 && (listOverride ?? maximized);
  const revisionOpen = !!insp.revision && (showRevision || !!insp.testing || !!insp.result);
  return (
    <>
      <Discard open={discard.open} path={discard.path} onClose={() => setDiscard({ ...discard, open: false })} />
      <ChangesToolbar insp={insp} count={files.length} totals={totals}
        collapsed={fold.all} toggleFold={() => setFold({ all: !fold.all, rev: fold.rev + 1 })}
        split={split} setSplit={setSplit} showList={showList} toggleList={() => setListOverride(!showList)}
        toggleRevision={() => setShowRevision(v => !v)} />
      <div className="changes-body">
        <div className="changes-main">
          <div className="files" ref={filesRef}>
            {largeSet && (
              <div className="changes-banner">
                <span>{bi(`改动文件较多（共 ${files.length} 个），已默认折叠其余文件以节省内存`, `Large diff (${files.length} files): collapsed remaining files to save memory`)}</span>
              </div>
            )}
            {revisionOpen && <RevisionActions insp={insp} close={() => setShowRevision(false)} />}
            {insp.prLink && <PullRequestActions insp={insp} />}
            {missingJump && <div className="notice">{t.labeled(bi("本回合暂无此文件的改动", "No diff for this file in this turn"), insp.jumpPath ?? "")}</div>}
            {insp.error && <div className="notice bad">{insp.error}</div>}
            {insp.loading && files.length === 0 && <FormBones />}
            {!insp.loading && files.length === 0 && (
              <div className="changes-empty">
                <div className="changes-empty-icon">
                  <FileDiff aria-hidden />
                </div>
                <div className="changes-empty-title">{insp.scope === "uncommitted" ? t.noUncommitted() : t.noChangesYet()}</div>
                {insp.ahead && <div className="changes-empty-sub">{insp.branch ? insp.branch + t.clauseSeparator() : ""}{insp.ahead}</div>}
                {insp.canPush && (
                  <Button primary className="changes-empty-btn" disabled={insp.pushing} onClick={() => act(Versta.push())}>
                    {insp.pushing ? <span className="spin" /> : <><ArrowUpFromLine size={14} />{bi("推送到远端", "Push to remote")}</>}
                  </Button>
                )}
              </div>
            )}
            {files.slice(0, drawn).map((f, idx) => (
              <ChangedFile
                key={insp.scope + ":" + f.id + ":" + fold.rev}
                collapsed={fold.rev > 0 ? fold.all : largeSet && idx > 0}
                expandRev={expandTarget.id === f.id ? expandTarget.rev : 0}
                file={f}
                split={split}
                scope={insp.scope}
                read={insp.read}
                onDiscard={ask}
                onContextMenu={openMenu}
              />
            ))}
            {drawn < files.length && <More key={drawn} onNear={() => setDrawn(drawn + batch)} />}
          </div>
          <ChangesReview insp={insp} />
          {insp.scope !== "base" && (files.length > 0 || insp.canPR && insp.scope === "uncommitted") && <CommitFooter />}
        </div>
        {showList && <ChangesFileList navigation={navigation} openMenu={openMenu} />}
      </div>
      <FileContextMenu
        target={ctx}
        onClose={() => setCtx(null)}
        onOpenInternal={(path) => {
          act(Versta.showInspectorTab("files").then(() => Versta.pickFile(path)));
        }}
      />
    </>
  );
}

function More({ onNear }: { onNear: () => void }) {
  const end = useRef<HTMLDivElement>(null);
  const near = useNear(end);
  useEffect(() => { if (near) onNear(); }, [near]); // eslint-disable-line react-hooks/exhaustive-deps
  return <div ref={end} style={{ height: 1 }} />;
}
