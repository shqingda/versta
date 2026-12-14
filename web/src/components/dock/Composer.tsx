import { ArrowUp, FileText, Image, Plus, Square, X } from "lucide-react";
import { type KeyboardEvent, type SyntheticEvent, useRef, useState } from "react";
import { act } from "../../actions";
import { useControl, useView } from "../../hooks";
import { composing } from "../../keys";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { MentionMenu } from "../MentionMenu";
import { SlashMenu } from "../SlashMenu";
import { AddMenu } from "./AddMenu";
import { useMentions, useSlash } from "./completions";
import { useDraft } from "./useDraft";

/** 把粘贴或拖入的图片交给 Go，由 Go 检查格式和大小。 */
function attachImages(files: File[]) {
  for (const f of files) {
    const read = new FileReader();
    read.onload = () => act(Versta.attachImage(f.name, String(read.result).split(",")[1] ?? ""));
    read.readAsDataURL(f);
  }
}

/**
 * 输入框。页面只管正在写的内容，发送后算什么由 Go 判断（Versta.submit）：
 * 回答问题、带理由的拒绝、命令，或者一次提问。
 */
export function Composer({ tall }: { tall: boolean }) {
  const composer = useView((s) => s.composer);
  const current = useView((s) => s.current);
  const sessionId = current?.id ?? "";
  const lastEscape = useRef(0);
  const area = useRef<HTMLTextAreaElement>(null);
  const [text, setText] = useDraft(area);
  const [cursor, setCursor] = useState(0);

  useControl("focus", () => area.current?.focus());
  useControl("btw", () => {
    setText((old) => "/btw " + old);
    area.current?.focus();
  });

  const busy = !!composer?.busy;
  const images = composer?.attachments ?? [];
  const ready = text.trim() !== "" || images.length > 0;
  const canSend = !!composer?.canSend && !!sessionId;

  const returnBreaks = useView((s) => s.app.returnKey === "newline");

  /** 换掉内容并放好光标。光标要等 React 写完输入框再放，否则会被重置到末尾。 */
  const place = (next: string, pos: number) => {
    setText(next);
    setCursor(pos);
    requestAnimationFrame(() => {
      area.current?.focus();
      area.current?.setSelectionRange(pos, pos);
    });
  };
  const slash = useSlash({ text, cursor, setText, place, sessionId, commands: composer?.commands });
  // 两个菜单不同时出现，/ 优先。
  const mentions = useMentions({ text, cursor, place, sessionId, blocked: slash.items.length > 0 });

  const lastSent = useRef("");
  const send = (steer = false) => {
    if (!canSend || !ready || composer?.imageWarning) return;
    const sent = text;
    if (sent.trim()) lastSent.current = sent;
    setText("");
    setCursor(0);
    slash.reopen();
    mentions.reopen();
    act(steer && busy ? Versta.steer(sessionId, sent) : Versta.submit(sessionId, sent));
  };

  const [adding, setAdding] = useState(false);
  /** 在光标处插入选中的文件，前面没有空白就补一个空格。 */
  const mention = (paths: string[]) => {
    const at = area.current?.selectionStart ?? text.length;
    const before = text.slice(0, at);
    const add = (before && !/\s$/.test(before) ? " " : "") + paths.map((p) => "@" + p + " ").join("");
    place(before + add + text.slice(at), at + add.length);
  };

  const syncCursor = (e: SyntheticEvent<HTMLTextAreaElement>) => setCursor(e.currentTarget.selectionStart ?? e.currentTarget.value.length);

  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (composing(e.nativeEvent)) return; // 按键属于输入法
    if (e.key !== "Escape") lastEscape.current = 0;
    if (slash.onKey(e) || mentions.onKey(e)) return;
    // 回车发送；设置为“换行”时改由 ⌘↩ 发送。
    // 运行中多按一个修饰键，发送方式就和默认的相反，见 Versta.steer。
    const sends = returnBreaks ? e.metaKey : !e.shiftKey;
    if (e.key === "Enter" && sends) {
      e.preventDefault();
      send(returnBreaks ? e.shiftKey : e.metaKey);
    } else if (e.key === "ArrowUp" && !text && lastSent.current) {
      e.preventDefault();
      place(lastSent.current, lastSent.current.length);
    } else if (e.key === "Tab" && !text.trim() && composer?.suggestion) {
      e.preventDefault();
      setText(composer.suggestion);
    } else if (e.key === "Escape" && composer?.side && !text.trim()) {
      e.preventDefault();
      act(Versta.dismissSide());
    } else if (e.key === "Escape" && busy && !text.trim() && !current?.state.startsWith("requires")) {
      e.preventDefault();
      act(Versta.cancel(sessionId));
    } else if (e.key === "Escape" && !e.repeat && !busy && !text && current && !current.start) {
      if (lastEscape.current && e.timeStamp - lastEscape.current < 500) {
        lastEscape.current = 0;
        act(Versta.rewindTurn(0));
      } else lastEscape.current = e.timeStamp;
    }
  };

  return (
    <div style={{ position: "relative" }}>
    <AddMenu open={adding} plan={!!composer?.plan} onClose={() => setAdding(false)} onMention={mention} />
    <SlashMenu items={slash.items} all={composer?.commands ?? []} sel={slash.sel} onPick={slash.pick} />
    <MentionMenu items={mentions.items} sel={mentions.sel} onPick={mentions.pick} />
    {composer?.imageWarning && <div className="notice warn" style={{ marginBottom: 6 }}>{composer.imageWarning}</div>}
    <div
      className={`composer lg ${tall ? "tall" : ""} ${images.length ? "has" : ""} ${canSend ? "" : "dis"}`}
      onDragOver={(e) => e.dataTransfer.types.includes("Files") && e.preventDefault()}
      onDrop={(e) => {
        if (!e.dataTransfer.files.length) return;
        e.preventDefault(); // 否则浏览器会直接打开这个文件
        if (canSend) attachImages([...e.dataTransfer.files]);
      }}
    >
      {images.length > 0 && (
        <div className="atts">
          {images.map((a) => (
            <span key={a.id} className="att m-in">
              {a.preview ? <img className="att-thumb" src={a.preview} alt={a.name} /> : a.kind === "file" ? <FileText /> : <Image />}
              <span className="ell">{a.name}</span>
              <button title={t.detach(a.name)} aria-label={t.detach(a.name)} onClick={() => act(Versta.detach(a.id))}>
                <X />
              </button>
            </span>
          ))}
        </div>
      )}
      {(() => {
        const marks = text.match(/(^|\s)(@[^\s@]+|\/[a-zA-Z0-9_:-]+)/g)?.map((m) => m.trim()) ?? [];
        if (!marks.length) return null;
        return (
          <div className="draft-marks">
            {marks.slice(0, 8).map((tok, i) => (
              <span key={i} className={`dmark ${tok.startsWith("/") ? "skill" : "mention"}`}>{tok}</span>
            ))}
          </div>
        );
      })()}
      <button className="plus" title={t.addToPrompt()} disabled={!canSend} aria-expanded={adding} onPointerDown={(e) => e.stopPropagation()} onClick={() => setAdding(!adding)}>
        <Plus />
      </button>
      <textarea
        ref={area}
        rows={1}
        value={text}
        aria-label={composer?.placeholder || t.composerPlaceholder()}
        placeholder={composer?.placeholder}
        disabled={!canSend}
        onChange={(e) => {
          const val = e.target.value;
          const pos = e.target.selectionStart;
          setText(val);
          setCursor(typeof pos === "number" && (pos > 0 || val.length === 0) ? pos : val.length);
          slash.reopen();
          mentions.reopen();
        }}
        onPaste={(e) => {
          const files = [...e.clipboardData.files];
          if (!files.length) return;
          e.preventDefault();
          attachImages(files);
        }}
        onSelect={syncCursor}
        onKeyUp={syncCursor}
        onCompositionEnd={syncCursor}
        onKeyDown={onKeyDown}
      />
      {current?.state === "running" && !ready ? (
        <button key="stop" className="send stop m-swap" title={t.stopEsc()} onClick={() => act(Versta.cancel(sessionId))}>
          <Square />
        </button>
      ) : (
        <button key="send" className={`send m-swap ${ready ? "ready" : ""}`} title={t.send()} disabled={!ready || !canSend} onClick={() => send()}>
          <ArrowUp />
        </button>
      )}
    </div>
    </div>
  );
}
