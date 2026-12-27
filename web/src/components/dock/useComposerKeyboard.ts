import { type KeyboardEvent, useLayoutEffect, useRef } from "react";
import { act } from "../../actions";
import { composing } from "../../keys";
import { Versta } from "../../mygo";
import { useMentions, useSlash } from "./completions";
import { getState } from "../../state/store";
import { type Recalled, recall } from "./recall";
import type { CurrentView, ComposerView } from "../../mygo";

/** 当前会话里发过的话，最早的在前。刚发出、还没进记录的那条也算。 */
function sentTexts(last?: string): string[] {
  const s = getState();
  const sent = s ? s.items.order.map((id) => s.items.byId[id]!).filter((it) => it.kind === "user_message" && it.text?.trim()).map((it) => it.text!) : [];
  if (last && sent.at(-1) !== last) sent.push(last);
  return sent.filter((x, i) => x !== sent[i - 1]);
}

export function useComposerKeyboard({ sessionId, busy, text, current, composer, returnBreaks, tucks, slash, mentions, send, place, setText, lastSentBySession }: {
  sessionId: string; busy: boolean; text: string; returnBreaks: boolean; tucks: boolean;
  current?: CurrentView | null; composer?: ComposerView | null;
  slash: ReturnType<typeof useSlash>; mentions: ReturnType<typeof useMentions>;
  send: (steer: boolean) => void; place: (text: string, pos: number) => void;
  setText: (text: string) => void; lastSentBySession: React.RefObject<Record<string, string>>;
}) {
  const lastEscape = useRef(0);
  // 按 ↑ 找回到了第几条；改过内容后就不再接着翻。
  const walked = useRef<Recalled | null>(null);
  useLayoutEffect(() => { lastEscape.current = 0; walked.current = null; }, [sessionId]);
  const onKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (composing(e.nativeEvent)) return; // 按键属于输入法
    if (e.key !== "Escape") lastEscape.current = 0;
    if (slash.onKey(e) || mentions.onKey(e)) return;
    // 回车发送；设置为“换行”时改由 ⌘↩ 发送。
    // 运行中多按一个修饰键，发送方式就和默认的相反，见 Versta.steer。
    const sends = returnBreaks ? e.metaKey : !e.shiftKey;
    if (e.key === "Enter" && sends) {
      e.preventDefault();
      if (composer?.continues && !text.trim() && !composer.attachments?.length) {
        if (!e.repeat) act(Versta.continueTurn(sessionId));
        return;
      }
      send(returnBreaks ? e.shiftKey : e.metaKey);
    } else if ((e.key === "ArrowUp" || e.key === "ArrowDown") && !e.shiftKey && !e.metaKey && !e.altKey && !e.ctrlKey && sessionId) {
      const box = e.currentTarget;
      if (box.selectionStart !== box.selectionEnd) return;
      const next = recall(sentTexts(lastSentBySession.current[sessionId]), walked.current, text, e.key === "ArrowUp", box.selectionStart);
      if (!next) return;
      e.preventDefault();
      walked.current = next;
      place(next.text, next.text.length);
    } else if (e.key === "Tab" && !text.trim() && composer?.suggestion) {
      e.preventDefault();
      setText(composer.suggestion);
    } else if (e.key === "Escape" && composer?.side && !text.trim()) {
      e.preventDefault();
      act(Versta.dismissSide());
    } else if (e.key === "Escape" && tucks) {
      return; // 面板放大时 Esc 只收起输入框，见 useTuck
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
  return onKeyDown;
}
