import { createPortal } from "react-dom";
import { CopyButton } from "@versta/ui";
import { messages as t } from "../locales";
import { useMemo, useState, useCallback } from "react";
import { Versta } from "../mygo";
import { splitStableMarkdown, toHTML } from "../markdown";
import { act } from "../actions";

/** Reply is the model's text; it streams in without motion. */
export function Reply({ text, streaming }: { text: string; streaming: boolean }) {
  const [stable, tail] = useMemo(
    () => (streaming ? splitStableMarkdown(text) : ["", text]),
    [text, streaming],
  );
  const stableHtml = useMemo(() => (stable ? toHTML(stable) : ""), [stable]);
  const tailHtml = useMemo(() => (tail ? toHTML(tail) : ""), [tail]);
  const [stableBlocks, setStableBlocks] = useState<HTMLElement[]>([]);
  const [tailBlocks, setTailBlocks] = useState<HTMLElement[]>([]);
  const attachStable = useCallback((el: HTMLDivElement | null) => {
    setStableBlocks(el ? Array.from(el.querySelectorAll<HTMLElement>("pre > code")) : []);
  }, [stableHtml]);
  const attachTail = useCallback((el: HTMLDivElement | null) => {
    setTailBlocks(el ? Array.from(el.querySelectorAll<HTMLElement>("pre > code")) : []);
  }, [tailHtml]);
  const stableMarkup = useMemo(
    () => (stableHtml ? <div ref={attachStable} dangerouslySetInnerHTML={{ __html: stableHtml }} /> : null),
    [stableHtml, attachStable],
  );
  const tailMarkup = useMemo(
    () => (tailHtml ? <div ref={attachTail} dangerouslySetInnerHTML={{ __html: tailHtml }} /> : null),
    [tailHtml, attachTail],
  );
  return (
    <div
      className="a m-in"
      onClick={(e) => {
        const link = (e.target as HTMLElement | null)?.closest<HTMLAnchorElement>("a[href]");
        if (!link) return;
        const href = link.getAttribute("href");
        if (href && /^https?:\/\//i.test(href)) {
          e.preventDefault();
          act(Versta.openLink(href));
        }
      }}
    >
      {stableMarkup}
      {tailMarkup}
      {stableBlocks.map((code, i) => createPortal(
        <CopyButton title={t.copyCode()} text={code.textContent ?? ""} />, code.parentElement!, `s-${i}`
      ))}
      {tailBlocks.map((code, i) => createPortal(
        <CopyButton title={t.copyCode()} text={code.textContent ?? ""} />, code.parentElement!, `t-${i}`
      ))}
      {streaming && <span className="caret" />}
    </div>
  );
}
