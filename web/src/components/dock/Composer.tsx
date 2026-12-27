import { bi } from "../../prefs";
import { Plus } from "lucide-react";
import { useCallback, useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
import { Button, CopyButton } from "@versta/ui";
import { useControl, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { MentionMenu } from "../MentionMenu";
import { SlashMenu } from "../SlashMenu";
import { AddMenu } from "./AddMenu";
import { useMentions, useSlash } from "./completions";
import { SendFailure } from "./SendFailure";
import { useDraft } from "./useDraft";
import { getState } from "../../store";
import { ComposerTarget } from "../../composerActions";
import { useEdgeLap } from "./edgeLap";
import { useLasting } from "./useLasting";
import { useComposerKeyboard } from "./useComposerKeyboard";
import { useComposerMeasure } from "./useComposerMeasure";
import { useComposerSubmit } from "./useComposerSubmit";
import { type Tuck, TuckedComposer } from "./Tuck";
import { useAttachments } from "./useAttachments";
import { ComposerAttachments } from "./ComposerAttachments";
import { ComposerInput } from "./ComposerInput";
import { ComposerToolbar } from "./ComposerToolbar";

/**
 * 输入框。页面只管正在写的内容，发送后算什么由 Go 判断（Versta.submit）：
 * 回答问题、带理由的拒绝、命令，或者一次提问。
 */
export function Composer({ tall, tuck }: { tall: boolean; tuck?: Tuck }) {
  const connection = useView((s) => s.app.connection);
  const composer = useView((s) => s.composer);
  const current = useView((s) => s.current);
  const sessionId = current?.id ?? "";
  const area = useRef<HTMLTextAreaElement>(null);
  const {
    text,
    setText,
    beginSubmit,
    commitSubmit,
    restoreSubmit,
    clearMatchingDraft,
    draftStatus,
    draftConflict,
    unsavedText,
    retryDraft,
    keepLocalDraft,
    useServerDraft,
    dismissDraftFailure,
  } = useDraft(area);
  const slowDraft = useLasting(draftStatus === "pending", 2000);
  const [cursor, setCursor] = useState(0);
  const focus = () => {
    if (tuck && !tuck.open) tuck.show();
    else area.current?.focus();
  };
  useControl("focus", focus);
  useControl("btw", () => {
    setText((old) => "/btw " + old);
    focus();
  });

  const busy = !!composer?.busy;
  // The edge light: on while the session's turn runs, then one last lap.
  const running = current?.state === "running";
  const [lap, setLap] = useState(false);
  const edge = useRef<HTMLSpanElement>(null);
  useEdgeLap(edge, running, lap);
  const wasRunning = useRef({ id: sessionId, running });
  useEffect(() => {
    const was = wasRunning.current;
    wasRunning.current = { id: sessionId, running };
    // Only a turn that ends here laps, not one left behind on switching.
    if (running || !was.running || was.id !== sessionId) return setLap(false);
    setLap(true);
    const id = setTimeout(() => setLap(false), 1600);
    return () => clearTimeout(id);
  }, [running, sessionId]);
  const images = composer?.attachments ?? [];
  const ready = text.trim() !== "" || images.length > 0;
  const canSend = !!composer?.canSend && !!sessionId;
  /** 在光标处插入选中的文件，前面没有空白就补一个空格。 */
  const mention = (paths: string[]) => {
    const at = area.current?.selectionStart ?? text.length;
    const before = text.slice(0, at);
    const add = (before && !/\s$/.test(before) ? " " : "") + paths.map((p) => "@" + p + " ").join("");
    place(before + add + text.slice(at), at + add.length);
  };

  const target = useContext(ComposerTarget);
  const { attachImages, attachFiles, pending, blocked, failed, failedBatch, dismissFailure } = useAttachments(sessionId, mention);
  const sendable = !failed && !pending && ready && canSend && !composer?.imageWarning;

  const [expanded, setExpanded] = useState(false);
  const [adding, setAdding] = useState(false);
  const [attachFeedback, setAttachFeedback] = useState("");
  useLayoutEffect(() => {
    setExpanded(false);
    setAdding(false);
    setAttachFeedback("");
  }, [sessionId]);
  useEffect(() => {
    if (!canSend || failed || pending) setAdding(false);
    else setAttachFeedback("");
  }, [canSend, failed, pending]);

  const handleAttachBlocked = useCallback((reason: "offline" | "failed") => {
    setAttachFeedback(reason === "failed" ? t.attachmentFailedBanner() : t.attachmentOffline());
  }, []);

  const tryAttachImages = useCallback(
    (files: File[]) => {
      if (!files.length) return;
      if (failed) {
        handleAttachBlocked("failed");
        return;
      }
      if (!canSend || pending) {
        handleAttachBlocked("offline");
        return;
      }
      setAttachFeedback("");
      void attachImages(files);
    },
    [failed, canSend, pending, handleAttachBlocked, attachImages],
  );

  const tryAttachFiles = useCallback(() => {
    if (failed) {
      handleAttachBlocked("failed");
      return;
    }
    if (!canSend || pending) {
      handleAttachBlocked("offline");
      return;
    }
    setAttachFeedback("");
    void attachFiles();
  }, [failed, canSend, pending, handleAttachBlocked, attachFiles]);

  const returnBreaks = useView((s) => s.app.returnKey === "newline") || expanded;
  const showSize = expanded || (sendable && !!text.trim());
  const { measure, wrapped } = useComposerMeasure();
  const stacked = tall || expanded || text.includes("\n") || (wrapped && !!text);

  /** 换掉内容并放好光标。光标要等 React 写完输入框再放，否则会被重置到末尾。 */
  const place = (next: string, pos: number) => {
    setText(next);
    setCursor(pos);
    requestAnimationFrame(() => {
      if (getState()?.current?.id !== sessionId) return;
      area.current?.focus();
      area.current?.setSelectionRange(pos, pos);
    });
  };
  const slash = useSlash({ text, cursor, setText, place, sessionId, commands: composer?.commands });
  // 两个菜单不同时出现，/ 优先。
  const mentions = useMentions({ text, cursor, place, sessionId, blocked: slash.items.length > 0 });

  const { send: submit, lastSentBySession, recoveryItems, dismissRecovery, restoreRecovery } = useComposerSubmit({
    sessionId,
    text,
    sendable,
    busy,
    resolvedSend: composer?.resolvedSend,
    onSubmitStart: () => {
      const previousDraft = beginSubmit();
      setExpanded(false);
      setCursor(0);
      slash.reopen();
      mentions.reopen();
      // An aside is answered right here.
      if (!/^\/btw\b/.test(text.trim())) tuck?.hide();
      return previousDraft;
    },
    onSubmitCommit: commitSubmit,
    onRestoreDirect: restoreSubmit,
    onClearMatchingDraft: clearMatchingDraft,
  });

  const send = (steer = false) => {
    if (!blocked()) submit(steer);
  };
  useLayoutEffect(() => {
    if (!target) return;
    target.current = {
      session: sessionId,
      attachFiles: tryAttachFiles,
      appendSelection(value) {
        if (getState()?.current?.id !== sessionId) return;
        setText((prev) => (prev ? prev + "\n" + value : value));
        focus();
      },
    };
    return () => {
      target.current = null;
    };
  }, [target, sessionId, tryAttachFiles, setText, tuck]); // eslint-disable-line react-hooks/exhaustive-deps
  const onKeyDown = useComposerKeyboard({ sessionId, busy, text, current, composer, returnBreaks, tucks: !!tuck, slash, mentions, send, place, setText, lastSentBySession });

  const failedBannerText = failedBatch?.files.length
    ? t.attachmentFailedFiles(failedBatch.files.join(", "))
    : t.attachmentFailedBanner();
  const recovery = recoveryItems[0];

  return (
    <div className="composer-slot">
    {tuck && <TuckedComposer tuck={tuck} session={sessionId} placeholder={composer?.placeholder ?? t.composerPlaceholder()}
      draft={text.trim().slice(0, 80) || images.map((i) => i.name).join(", ")}
      alert={recovery ? recovery.reason || t.sendUnconfirmed() : failed ? failedBannerText : draftStatus === "conflict" || draftStatus === "failed" ? t.draftSaveFailed() : ""} />}
    <div className="tucks" inert={!!tuck && !tuck.open}>
    <AddMenu open={adding} plan={!!composer?.plan} goal={!!composer?.goal} onClose={() => setAdding(false)} onAttach={tryAttachFiles} />
    <SlashMenu items={slash.items} all={composer?.commands ?? []} sel={slash.sel} onSelect={slash.setSel} onPick={slash.pick} />
    <MentionMenu items={mentions.items} sel={mentions.sel} onSelect={mentions.setSel} onPick={mentions.pick} />
    {draftStatus === "conflict" && draftConflict ? (
      <div role="alert" className="composer-banner warn draft-conflict-banner">
        <div className="notice-row">
          <strong>{draftConflict.serverBase ? t.draftConflict() : t.draftSaveFailed()}</strong>
          <div className="notice-acts">
            <Button small disabled={!draftConflict.serverBase} primary onClick={keepLocalDraft}>{t.draftKeepLocal()}</Button>
            <Button small disabled={!draftConflict.serverBase} onClick={useServerDraft}>{t.draftUseServer()}</Button>
          </div>
        </div>
        <div className="draft-conflict-diff">
          <div className="draft-conflict-pane">
            <div className="draft-pane-label">{t.draftKeepLocal()}</div>
            <pre>{draftConflict.localText || "—"}</pre>
          </div>
          <div className="draft-conflict-pane">
            <div className="draft-pane-label">{t.draftUseServer()}</div>
            <pre>{draftConflict.serverText || "—"}</pre>
          </div>
        </div>
      </div>
    ) : draftStatus === "failed" ? (
      <div role="alert" className="composer-banner warn draft-failed-banner">
        <div className="notice-row">
          <strong>{t.draftSaveFailed()}</strong>
          <div className="notice-acts">
            <Button small primary onClick={retryDraft}>{t.retry()}</Button>
            {(unsavedText ?? text) && <CopyButton title={t.copy()} text={unsavedText ?? text} />}
            <Button small onClick={dismissDraftFailure}>{t.close()}</Button>
          </div>
        </div>
        {unsavedText && (
          <details>
            <summary>{bi("查看详情", "Details")}</summary>
            <div className="failure-detail sel">{unsavedText}</div>
          </details>
        )}
      </div>
    ) : connection === "disconnected" && (composer?.canEdit || draftStatus === "pending" || draftStatus === "retrying") ? (
      <div role="status" className="composer-banner warn draft-status-banner">{t.draftOfflinePending()}</div>
    ) : draftStatus === "retrying" ? (
      <div role="status" className="composer-banner warn draft-status-banner">{t.draftRetrying()}</div>
    ) : slowDraft ? (
      <div role="status" className="composer-banner info draft-status-banner">{t.draftPending()}</div>
    ) : null}
    {failed && (
      <div role="alert" className="composer-banner warn attach-failed-banner">
        <div className="notice-row">
          <strong>{failedBannerText}</strong>
          <div className="notice-acts">
            <Button
              small
              disabled={pending}
              onClick={() => {
                setAttachFeedback("");
                dismissFailure();
              }}
            >
              {t.attachmentDiscardBatch()}
            </Button>
          </div>
        </div>
        {failedBatch?.message && <div className="draft-detail">{failedBatch.message}</div>}
      </div>
    )}
    {attachFeedback && (!failed || attachFeedback !== failedBannerText) && (
      <div role="status" className="composer-banner warn attach-feedback">
        {attachFeedback}
      </div>
    )}
    {recovery && (
      <div className="send-failure" data-recovery-kind={recovery.kind}>
        <div className="notice-row">
          <strong role="alert">
            {recovery.kind === "uncertain" || recovery.kind === "unknown"
              ? t.sendUnconfirmed()
              : (recovery.reason || t.sendUnconfirmed())}
          </strong>
          <div className="notice-acts">
            {recovery.text && <CopyButton title={t.copy()} text={recovery.text} />}
            {recovery.text && (
              <Button
                small
                className="restore"
                onClick={() => restoreRecovery(recovery, text, (value) => place(value, value.length))}
              >
                {text && text !== recovery.text ? bi("追加到草稿", "Append to draft") : bi("恢复文字", "Restore text")}
              </Button>
            )}
            <Button small onClick={() => dismissRecovery(recovery)}>{bi("忽略", "Dismiss")}</Button>
          </div>
        </div>
        {(recovery.reason || recovery.text) && (
          <details>
            <summary>
              {bi("查看详情", "Details")}
              {recoveryItems.length > 1 && ` (1/${recoveryItems.length})`}
            </summary>
            <div className="failure-detail sel">
              {recovery.reason}
              {recovery.text && (recovery.reason ? "\n\n" + recovery.text : recovery.text)}
            </div>
          </details>
        )}
      </div>
    )}
    <SendFailure session={sessionId} draft={text} restore={(value) => place(value, value.length)} />
    {composer?.imageWarning && <div className="notice warn" style={{ marginBottom: 6 }}>{composer.imageWarning}</div>}
    <div
      className={`composer ${running ? "edge-run" : lap ? "edge-done" : ""} ${stacked ? "tall" : ""} ${expanded ? "expanded" : ""} ${showSize ? "resizable" : ""} ${images.length ? "has" : ""} ${composer?.canEdit ? "" : "dis"}`}
      onDragOver={(e) => e.dataTransfer.types.includes("Files") && e.preventDefault()}
      onDrop={(e) => {
        if (!e.dataTransfer.files.length) return;
        e.preventDefault(); // 否则浏览器会直接打开这个文件
        tryAttachImages([...e.dataTransfer.files]);
      }}
    >
      <div ref={measure} className="composer-measure" aria-hidden="true">{text.slice(0, 512)}</div>
      <span ref={edge} className="edge" aria-hidden="true"><i /></span>
      <ComposerAttachments images={images} disabled={!canSend || pending} />
      <button
        className="plus"
        title={t.addToPrompt()}
        disabled={!canSend || failed || pending}
        aria-expanded={adding}
        onPointerDown={(e) => e.stopPropagation()}
        onClick={() => setAdding(!adding)}
      >
        <Plus />
      </button>
      <ComposerInput
        area={area}
        text={text}
        placeholder={composer?.placeholder}
        canSend={canSend}
        canEdit={!!sessionId && !!composer?.canEdit}
        failed={failed}
        stacked={stacked}
        expanded={expanded}
        setText={setText}
        setCursor={setCursor}
        reopen={() => { slash.reopen(); mentions.reopen(); }}
        dismiss={mentions.dismiss}
        attachImages={tryAttachImages}
        onAttachBlocked={handleAttachBlocked}
        onKeyDown={onKeyDown}
      />
      <ComposerToolbar sessionId={sessionId} showSize={showSize} expanded={expanded}
        toggleSize={() => { setExpanded(!expanded); area.current?.focus(); }}
        stop={running && !ready} sendable={sendable} send={send} />
    </div>
    </div>
    </div>
  );
}
