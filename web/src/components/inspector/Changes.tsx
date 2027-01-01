import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { PanelContent, useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Button } from "@versta/ui";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import { FormBones } from "../Bones";
import { ChangedFile } from "./ChangedFile";
import { ChangesBar } from "./ChangesBar";
import { ChangesFileList } from "./ChangesFileList";
import { ChangesReview } from "./ChangesReview";
import { CommitFooter } from "./CommitFooter";
import { Discard } from "./Discard";
import { FileContextMenu, type FileContextTarget } from "./FileContextMenu";
import { Pane, useList } from "./Pane";
import { PullRequestActions } from "./PullRequestActions";
import { RevisionActions } from "./RevisionActions";
import { batch, useChangesNavigation } from "./useChangesNavigation";
import { useNear } from "./useNear";

/** 超过这个文件数时默认只展开首个文件，避免大变更集同时渲染所有 diff 占满内存。 */
const largeSetThreshold = 15;

/** 改动：逐个文件审查，给行写意见，底部是意见和提交。 */
export function Changes() {
  const insp = useContext(PanelContent)?.inspector;
  const [fold, setFold] = useState({ all: false, rev: 0 });
  const [split, setSplit] = useState(false);
  const [discard, setDiscard] = useState({ path: "", open: false });
  const ask = useCallback((path: string) => setDiscard({ path, open: true }), []);
  const [showRevision, setShowRevision] = useState<boolean>();
  const [asksPR, askPR] = useState(false);
  const [ctx, setCtx] = useState<FileContextTarget | null>(null);
  useDismiss(!!ctx, () => setCtx(null));
  const openMenu = useCallback((e: React.MouseEvent, path: string) => {
    e.preventDefault();
    e.stopPropagation();
    setCtx({ x: e.clientX, y: e.clientY, path });
  }, []);
  const navigation = useChangesNavigation();
  const list = useList(!!insp?.maximized);
  const { files, drawn, setDrawn, expandTarget, filesRef, jumpTo } = navigation;
  const request = insp?.testRequest;
  useLayoutEffect(() => {
    if (!request) return;
    setShowRevision(true);
    if (filesRef.current) filesRef.current.scrollTop = 0;
  }, [request, filesRef]);
  if (!insp) return null;
  const count = files.length;
  const uncommitted = insp.scope === "uncommitted";
  const missingJump = insp.jumpPath && !insp.loading && !files.some(f =>
    (!insp.jumpTurn || f.turnSeq === insp.jumpTurn) && (f.path === insp.jumpPath || f.abs === insp.jumpPath));
  const largeSet = count > largeSetThreshold;
  const revisionOpen = !!(insp.revision || insp.testSummary) && (showRevision ?? !!(insp.testing || insp.testSummary));
  const commits = uncommitted && count > 0;
  // One dark button at a time: what is written first, then what is changed.
  const lead = insp.remarks?.length ? "remarks" : commits ? "commit" : "";
  const undoAll = uncommitted ? insp.canDiscard && (() => ask(""))
    : insp.scope !== "base" && insp.canRevert && (() => act(Versta.revertAll()));
  return (
    <>
      <Discard open={discard.open} path={discard.path} onClose={() => setDiscard({ ...discard, open: false })} />
      <Pane kind="ctab"
        bar={<ChangesBar insp={insp} count={count} list={list}
          collapsed={fold.all} toggleFold={() => setFold({ all: !fold.all, rev: fold.rev + 1 })}
          split={split} setSplit={setSplit}
          toggleRevision={() => setShowRevision(!revisionOpen)} undoAll={undoAll || undefined} />}
        list={count > 0 && list.on && <ChangesFileList navigation={{ ...navigation, jumpTo: (id, i) => { list.done(); jumpTo(id, i); } }} openMenu={openMenu} />}
        foot={<>
          <ChangesReview insp={insp} />
          {(commits || uncommitted && insp.canPR) && <CommitFooter files={files} primary={lead === "commit" || count === 0} asksPR={asksPR} askPR={askPR} />}
        </>}>
        <div className="files" ref={filesRef}>
          {revisionOpen && <RevisionActions insp={insp} close={() => setShowRevision(false)} />}
          {insp.prLink && <PullRequestActions insp={insp} primary={!lead} />}
          {missingJump && <div className="notice">{t.labeled(bi("本回合暂无此文件的改动", "No diff for this file in this turn"), insp.jumpPath ?? "")}</div>}
          {insp.error && <div className="notice bad">{insp.error}</div>}
          {insp.loading && count === 0 && <FormBones />}
          {!insp.loading && !insp.error && count === 0 && (
            <div className="changes-empty">
              <b>{uncommitted ? t.noUncommitted() : t.noChangesYet()}</b>
              {insp.ahead && <span>{insp.branch ? insp.branch + t.clauseSeparator() : ""}{insp.ahead}</span>}
              {(insp.canPush || uncommitted && insp.canPR) && !asksPR && (
                <div className="btns">
                  {insp.canPush && <Button primary disabled={insp.pushing} onClick={() => act(Versta.push())}>{insp.pushing ? <span className="spin" /> : t.push()}</Button>}
                  {uncommitted && insp.canPR && <Button primary={!insp.canPush} onClick={() => askPR(true)}>{t.createPR()}</Button>}
                </div>
              )}
            </div>
          )}
          {files.slice(0, drawn).map((f, idx) => (
            <ChangedFile
              key={insp.scope + ":" + f.id + ":" + fold.rev}
              first={idx === 0}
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
          {drawn < count && <Further key={drawn} onNear={() => setDrawn(drawn + batch)} />}
        </div>
      </Pane>
      <FileContextMenu target={ctx} onClose={() => setCtx(null)} onOpenInternal={(path) => act(Versta.pickFile(path))} />
    </>
  );
}

function Further({ onNear }: { onNear: () => void }) {
  const end = useRef<HTMLDivElement>(null);
  const near = useNear(end);
  useEffect(() => { if (near) onNear(); }, [near]); // eslint-disable-line react-hooks/exhaustive-deps
  return <div ref={end} style={{ height: 1 }} />;
}
