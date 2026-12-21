import { useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { act } from "../../actions";
import { useView } from "../../hooks";
import { Versta } from "../../mygo";

/**
 * 输入框的内容。打字时只改页面状态，停手片刻后把草稿存进 Go；
 * 换会话或 Go 换了草稿（例如回到之前的提问）时，再从 Go 取回来。
 */
export function useDraft(area: RefObject<HTMLTextAreaElement | null>) {
  const composer = useView((s) => s.composer);
  const sessionId = useView((s) => s.current?.id) ?? "";
  const [text, setText] = useState(composer?.draft ?? "");
  const loaded = useRef(""); // 输入框里是哪个会话的草稿
  const taken = useRef(""); // 已取过的草稿版本，避免同一份再次盖掉新输入
  const saved = useRef(""); // Go 里最后一次的内容

  useLayoutEffect(() => {
    if (!composer) return;
    const now = `${composer.draftFor ?? ""} ${composer.draftRev ?? 0}`;
    if (now === taken.current) return;
    // 离开的会话最后几个字可能还没来得及存，先补上。
    if (loaded.current && loaded.current !== composer.draftFor && text !== saved.current) act(Versta.setDraft(loaded.current, text));
    taken.current = now;
    loaded.current = composer.draftFor ?? "";
    saved.current = composer.draft ?? "";
    if (text !== saved.current) setText(saved.current);
    area.current?.focus();
  }, [composer?.draftFor, composer?.draftRev, composer?.draft]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!sessionId || loaded.current !== sessionId) return;
    const id = setTimeout(() => {
      saved.current = text;
      act(Versta.setDraft(sessionId, text));
    }, 400);
    return () => clearTimeout(id);
  }, [text, sessionId]);

  return [text, setText] as const;
}
