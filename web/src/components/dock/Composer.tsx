import { ArrowUp, FileText, Image, Maximize2, Minimize2, Plus, Square, X } from "lucide-react";
import { type KeyboardEvent, type ReactNode, type SyntheticEvent, useEffect, useEffectEvent, useLayoutEffect, useRef, useState } from "react";
import { act } from "../../actions";
import { useControl, useView } from "../../hooks";
import { composing } from "../../keys";
import { messages as t } from "../../locales";
import { bi } from "../../prefs";
import { Versta } from "../../mygo";
import { MentionMenu, mentionFilePath } from "../MentionMenu";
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

/** 把输入框里的开头 /命令 和 @引用 拆成高亮片段，保持字宽与换行和 textarea 完全一致。 */
function renderComposerHighlights(text: string): ReactNode {
  if (!text) return null;
  const parts: ReactNode[] = [];
  let idx = 0;
  let key = 0;

  // 开头 /command（仅在文本开头且后接空白或结尾时高亮）
  const slashMatch = /^(\/[a-zA-Z0-9_:-]+)(?=\s|$)/.exec(text);
  if (slashMatch) {
    parts.push(<span key={key++} className="tok-slash">{slashMatch[1]}</span>);
    idx = slashMatch[1]!.length;
  }

  // @mentions（在开头或空白之后的 @token）
  const re = /(^|\s)([@＠][^\s@＠]+)/g;
  re.lastIndex = idx;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) {
    const lead = m[1]!;
    const tok = m[2]!;
    const tokStart = m.index + lead.length;
    if (tokStart > idx) {
      parts.push(text.slice(idx, tokStart));
    }
    parts.push(<span key={key++} className="tok-mention" data-file={mentionFilePath(tok)}>{tok}</span>);
    idx = tokStart + tok.length;
  }
  if (idx < text.length) {
    parts.push(text.slice(idx));
  }
  if (text.endsWith("\n")) {
    parts.push("\u200b");
  }
  return parts;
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
  const hlRef = useRef<HTMLDivElement>(null);

  // 高亮层不接收鼠标事件，按每行的实际范围判断，保留 textarea 的拖选和滚动。
  const fileAt = (x: number, y: number): string | undefined => {
    for (const span of hlRef.current?.querySelectorAll<HTMLElement>("[data-file]") ?? []) {
      const path = span.dataset.file;
      if (path && Array.from(span.getClientRects()).some((r) => x >= r.left && x < r.right && y >= r.top && y < r.bottom)) return path;
    }
    return undefined;
  };
  const [text, setText] = useDraft(area);
  const [cursor, setCursor] = useState(0);
  const [ime, setIme] = useState(false);

  const syncScroll = () => {
    if (hlRef.current && area.current) {
      hlRef.current.scrollTop = area.current.scrollTop;
    }
  };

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
  const sendable = ready && canSend && !composer?.imageWarning;

  const [expanded, setExpanded] = useState(false);
  useLayoutEffect(() => setExpanded(false), [sessionId]);
  const returnBreaks = useView((s) => s.app.returnKey === "newline") || expanded;
  const showSize = expanded || (sendable && !!text.trim());
  const measure = useRef<HTMLDivElement>(null);
  const [wrapped, setWrapped] = useState(false);
  // Measure at the single-row width even after moving the buttons below the text.
  // Otherwise the extra space can unwrap the last word and oscillate between layouts.
  useLayoutEffect(() => {
    const probe = measure.current!;
    const check = () => setWrapped(probe.offsetHeight > 20);
    const observer = new ResizeObserver(check);
    observer.observe(probe);
    check();
    return () => observer.disconnect();
  }, []);
  const stacked = tall || expanded || text.includes("\n") || (wrapped && !!text);
  useLayoutEffect(syncScroll, [text, stacked, expanded]);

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

  const lastSentBySession = useRef<Record<string, string>>({});
  const send = (steer = false) => {
    if (!sendable) return;
    const sent = text;
    if (sent.trim() && sessionId) lastSentBySession.current[sessionId] = sent;
    setExpanded(false);
    setText("");
    setCursor(0);
    slash.reopen();
    mentions.reopen();
    act(steer && busy ? Versta.steer(sessionId, sent) : Versta.submit(sessionId, sent));
  };

  const attachSource = useEffectEvent(async () => {
    const paths = await Versta.attachFiles().catch(() => []);
    if (paths.length) mention(paths);
    area.current?.focus();
  });
  useEffect(() => {
    const attach = () => void attachSource();
    window.addEventListener("versta:attach-source", attach);
    return () => window.removeEventListener("versta:attach-source", attach);
  }, []);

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
    } else if (e.key === "ArrowUp" && !text && sessionId && lastSentBySession.current[sessionId]) {
      e.preventDefault();
      const prev = lastSentBySession.current[sessionId];
      place(prev, prev.length);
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
    <AddMenu open={adding} plan={!!composer?.plan} goal={!!composer?.goal} onClose={() => setAdding(false)} onMention={mention} />
    <SlashMenu items={slash.items} all={composer?.commands ?? []} sel={slash.sel} onPick={slash.pick} />
    <MentionMenu items={mentions.items} sel={mentions.sel} onPick={mentions.pick} />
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
      <button className="plus" title={t.addToPrompt()} disabled={!canSend} aria-expanded={adding} onPointerDown={(e) => e.stopPropagation()} onClick={() => setAdding(!adding)}>
        <Plus />
      </button>
      <div className={`composer-field ${text && !ime ? "hl-on" : ""}`}>
        <div className="composer-hl" ref={hlRef} aria-hidden="true">
          {renderComposerHighlights(text)}
        </div>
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
          onClick={(e) => {
            const input = e.currentTarget;
            if (ime || e.detail !== 1 || input.selectionStart !== input.selectionEnd) return;
            const path = fileAt(e.clientX, e.clientY);
            if (path) {
              mentions.dismiss();
              act(Versta.showInspectorTab("files").then(() => Versta.pickFile(path)));
            }
          }}
          onMouseMove={(e) => {
            // 落在可点开的 @引用上显示手形；按住拖选时保持文本光标。
            const over = !ime && e.buttons === 0 && fileAt(e.clientX, e.clientY) !== undefined;
            e.currentTarget.classList.toggle("over-ref", over);
          }}
          onMouseLeave={(e) => e.currentTarget.classList.remove("over-ref")}
          onPaste={(e) => {
            const files = [...e.clipboardData.files];
            if (!files.length) return;
            e.preventDefault();
            attachImages(files);
          }}
          onScroll={syncScroll}
          onSelect={syncCursor}
          onKeyUp={syncCursor}
          onCompositionStart={() => setIme(true)}
          onCompositionEnd={(e) => {
            setIme(false);
            syncCursor(e);
          }}
          onKeyDown={onKeyDown}
        />
      </div>
      {showSize && (
        <button
          className="composer-size"
          aria-label={expanded ? bi("收起输入框", "Collapse composer") : bi("展开输入框", "Expand composer")}
          aria-expanded={expanded}
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => {
            setExpanded(!expanded);
            area.current?.focus();
          }}
        >
          {expanded ? <Minimize2 /> : <Maximize2 />}
        </button>
      )}
      {current?.state === "running" && !ready ? (
        <button key="stop" className="send stop m-swap" title={t.stopEsc()} onClick={() => act(Versta.cancel(sessionId))}>
          <Square />
        </button>
      ) : (
        <button key="send" className={`send m-swap ${sendable ? "ready" : ""}`} title={t.send()} disabled={!sendable} onClick={() => send()}>
          <ArrowUp />
        </button>
      )}
    </div>
    </div>
  );
}
