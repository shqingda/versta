import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";
import { draftWrites } from "./draftWrites";
import { reportSendFailure } from "./SendFailure";
import { useView } from "../../hooks";
import { Versta } from "../../mygo";

const writes = draftWrites((id, text, base) => Versta.setDraft(id, text, base),
  (id, text, error) => reportSendFailure(id, text, error, true));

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
  const queued = useRef(""); // 最后交给写入队列的内容，不代表已落盘
  const connection = useView(s => s.app.connection);
  useLayoutEffect(() => writes.ready(connection === "ready" || connection === "syncing"), [connection]);

  const typed = useRef(text);
  typed.current = text;

  // 不等停手，马上存：切走、隐藏窗口或退出时，最后几个字也要留下。
  const flush = useCallback(() => {
    if (!loaded.current || typed.current === queued.current) return;
    queued.current = typed.current;
    writes.save(loaded.current, typed.current);
  }, []);
  useEffect(() => {
    // 按下 ⌘ 也算：⌘Q 退出时页面收不到别的通知。
    const key = (e: KeyboardEvent) => { if (e.key === "Meta") flush(); };
    window.addEventListener("keydown", key, true);
    window.addEventListener("blur", flush);
    window.addEventListener("pagehide", flush);
    document.addEventListener("visibilitychange", flush);
    return () => {
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("blur", flush);
      window.removeEventListener("pagehide", flush);
      document.removeEventListener("visibilitychange", flush);
      flush();
    };
  }, [flush]);

  useLayoutEffect(() => {
    if (!composer) return;
    const now = `${composer.draftFor ?? ""} ${composer.draftRev ?? 0}`;
    if (now === taken.current) return;
    // 离开的会话最后几个字可能还没来得及存，先补上。
    if (loaded.current !== composer.draftFor) flush();
    taken.current = now;
    loaded.current = composer.draftFor ?? "";
    queued.current = writes.open(loaded.current, composer.draftBase ?? "", composer.draft ?? "");
    if (text !== queued.current) setText(queued.current);
    area.current?.focus();
  }, [composer?.draftFor, composer?.draftRev, composer?.draft]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!sessionId || loaded.current !== sessionId) return;
    const id = setTimeout(flush, 400);
    return () => clearTimeout(id);
  }, [text, sessionId, flush]);

  const clearDraft = () => {
    if (loaded.current && queued.current !== "") writes.save(loaded.current, "");
    queued.current = typed.current = "";
    setText("");
  };
  return [text, setText, clearDraft] as const;
}
