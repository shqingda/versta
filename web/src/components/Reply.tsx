import { createPortal } from "react-dom";
import { CopyButton } from "@versta/ui";
import { messages as t } from "../locales";
import { useMemo, useState, useCallback } from "react";
import { Versta } from "../mygo";
import { toHTML } from "../markdown";
import { act } from "../actions";

/** Reply is the model's text; it streams in without motion. */
export function Reply({ text, streaming }: { text: string; streaming: boolean }) {
  const html = useMemo(() => toHTML(text), [text]);
  const [blocks, setBlocks] = useState<HTMLElement[]>([]);
  const attach = useCallback((el: HTMLDivElement | null) => {
    if (el) setBlocks(Array.from(el.querySelectorAll<HTMLElement>("pre > code")));
  }, [html]);
  const markup = useMemo(() => <div ref={attach} dangerouslySetInnerHTML={{ __html: html }} />, [html, attach]);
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
      {markup}
      {blocks.map((code, i) => createPortal(
        <CopyButton title={t.copyCode()} text={code.textContent ?? ""} />, code.parentElement!, i
      ))}
      {streaming && <span className="caret" />}
    </div>
  );
}
