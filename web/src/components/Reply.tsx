import { useComposerActions } from "../composerActions";
import { useView } from "../hooks";
import { createPortal } from "react-dom";
import { Button, CopyButton } from "@versta/ui";
import { messages as t } from "../locales";
import { useMemo, useState, useCallback } from "react";
import { Versta } from "../mygo";
import { splitStableMarkdown, toHTML } from "../markdown";
import { act } from "../actions";
import { bi } from "../prefs";
import { ReplyBoundary } from "./ReplyBoundary";
import { LoomKit } from "loomkit";

function SmallButton(props: React.ComponentProps<"button">) {
  return <Button small {...props} />;
}

export function Reply({ text, streaming, interactive = false }: { text: string; streaming: boolean; interactive?: boolean }) {
  const composer = useComposerActions(useView(s => s.current?.id));
  if (!interactive) return <MarkdownReply text={text} streaming={streaming} />;
  return <ReplyBoundary text={text}><LoomKit content={text} streaming={streaming} className="a loom-panel" Button={SmallButton}
    pending={<div role="status" className="l2">{bi("正在生成交互界面…", "Building interactive view…")}</div>}
    Markdown={MarkdownReply}
    actionLabel={bi("将选择加入草稿", "Add selection to draft")}
    onAction={value => composer()?.appendSelection(JSON.stringify(value))}
  /></ReplyBoundary>;
}

function MarkdownReply({ text, streaming }: { text: string; streaming: boolean }) {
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
