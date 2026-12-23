import { Plus } from "lucide-react";
import { useContext, useEffect, useLayoutEffect, useRef, useState } from "react";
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
import { useComposerKeyboard } from "./useComposerKeyboard";
import { useComposerMeasure } from "./useComposerMeasure";
import { useComposerSubmit } from "./useComposerSubmit";
import { useAttachments } from "./useAttachments";
import { ComposerAttachments } from "./ComposerAttachments";
import { ComposerInput } from "./ComposerInput";
import { ComposerToolbar } from "./ComposerToolbar";

/**
 * 输入框。页面只管正在写的内容，发送后算什么由 Go 判断（Versta.submit）：
 * 回答问题、带理由的拒绝、命令，或者一次提问。
 */
export function Composer({ tall }: { tall: boolean }) {
  const composer = useView((s) => s.composer);
  const current = useView((s) => s.current);
  const sessionId = current?.id ?? "";
  const area = useRef<HTMLTextAreaElement>(null);
  const [text, setText, clearDraft] = useDraft(area);
  const [cursor, setCursor] = useState(0);
  useControl("focus", () => area.current?.focus());
  useControl("btw", () => {
    setText((old) => "/btw " + old);
    area.current?.focus();
  });

  const busy = !!composer?.busy;
  // The edge light: on while the session's turn runs, then one last lap.
  const running = current?.state === "running";
  const [lap, setLap] = useState(false);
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
  const { attachImages, attachFiles, pending, blocked } = useAttachments(sessionId, mention);
  const sendable = !pending && ready && canSend && !composer?.imageWarning;

  const [expanded, setExpanded] = useState(false);
  useLayoutEffect(() => setExpanded(false), [sessionId]);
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

  const { send: submit, lastSentBySession } = useComposerSubmit(sessionId, text, sendable, busy, () => {
    setExpanded(false);
    clearDraft();
    setCursor(0);
    slash.reopen();
    mentions.reopen();
  });

  const [adding, setAdding] = useState(false);
  const send = (steer = false) => { if (!blocked()) submit(steer); };
  useLayoutEffect(() => {
    if (!target) return;
    target.current = {
      session: sessionId, attachFiles,
      appendSelection(value) {
        if (getState()?.current?.id !== sessionId) return;
        setText(prev => prev ? prev + "\n" + value : value);
        area.current?.focus();
      },
    };
    return () => { target.current = null; };
  }, [target, sessionId, attachFiles, setText]);
  const onKeyDown = useComposerKeyboard({ sessionId, busy, text, current, composer, returnBreaks, slash, mentions, send, place, setText, lastSentBySession });

  return (
    <div style={{ position: "relative" }}>
    <AddMenu open={adding} plan={!!composer?.plan} goal={!!composer?.goal} onClose={() => setAdding(false)} onAttach={attachFiles} />
    <SlashMenu items={slash.items} all={composer?.commands ?? []} sel={slash.sel} onSelect={slash.setSel} onPick={slash.pick} />
    <MentionMenu items={mentions.items} sel={mentions.sel} onSelect={mentions.setSel} onPick={mentions.pick} />
    <SendFailure session={sessionId} draft={text} restore={value => place(value, value.length)} />
    {composer?.imageWarning && <div className="notice warn" style={{ marginBottom: 6 }}>{composer.imageWarning}</div>}
    <div
      className={`composer lg ${running ? "edge-run" : lap ? "edge-done" : ""} ${stacked ? "tall" : ""} ${expanded ? "expanded" : ""} ${showSize ? "resizable" : ""} ${images.length ? "has" : ""} ${canSend ? "" : "dis"}`}
      onDragOver={(e) => e.dataTransfer.types.includes("Files") && e.preventDefault()}
      onDrop={(e) => {
        if (!e.dataTransfer.files.length) return;
        e.preventDefault(); // 否则浏览器会直接打开这个文件
        if (canSend) attachImages([...e.dataTransfer.files]);
      }}
    >
      <div ref={measure} className="composer-measure" aria-hidden="true">{text.slice(0, 512)}</div>
      <span className="edge" aria-hidden="true"><i /></span>
      <ComposerAttachments images={images} />
      <button className="plus" title={t.addToPrompt()} disabled={!canSend} aria-expanded={adding} onPointerDown={(e) => e.stopPropagation()} onClick={() => setAdding(!adding)}>
        <Plus />
      </button>
      <ComposerInput area={area} text={text} placeholder={composer?.placeholder} canSend={canSend}
        stacked={stacked} expanded={expanded} setText={setText} setCursor={setCursor}
        reopen={() => { slash.reopen(); mentions.reopen(); }} dismiss={mentions.dismiss}
        attachImages={attachImages} onKeyDown={onKeyDown} />
      <ComposerToolbar sessionId={sessionId} showSize={showSize} expanded={expanded}
        toggleSize={() => { setExpanded(!expanded); area.current?.focus(); }}
        stop={running && !ready} sendable={sendable} send={send} />
    </div>
    </div>
  );
}
