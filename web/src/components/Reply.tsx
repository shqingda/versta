import { useComposerActions } from "../composerActions";
import { useView } from "../hooks";
import { createPortal } from "react-dom";
import { Button, CopyButton } from "@versta/ui";
import { messages as t } from "../locales";
import { useLayoutEffect, useRef, useState } from "react";
import { type Tok, Versta } from "../mygo";
import { splitStableMarkdown, toChatHTML, toHTML } from "../markdown";
import { type Drawn, drawReply, lightUp } from "../replyDom";
import { act } from "../actions";
import { bi } from "../prefs";
import { ReplyBoundary } from "./ReplyBoundary";
import { LoomKit } from "../loomkit";
import { part } from "../part";

const GeneratedApp = part(() => import("./GeneratedApp").then(m => m.GeneratedApp));

function SmallButton(props: React.ComponentProps<"button">) {
  return <Button small {...props} />;
}

export function Reply({ text, streaming, messageId }: { text: string; streaming: boolean; messageId?: string }) {
  const composer = useComposerActions(useView(s => s.current?.id));
  if (!messageId) return <MarkdownReply text={text} streaming={streaming} />;
  return <ReplyBoundary text={text}><LoomKit App={GeneratedApp} messageId={messageId} content={text} streaming={streaming} className="loom-panel" Button={SmallButton}
    pending={<div role="status" className="l2">{bi("正在生成交互界面…", "Building interactive view…")}</div>}
    Markdown={ChatReply}
    toolLabels={{
      run: bi("运行试算", "Run estimate"), retry: bi("重试", "Retry"), busy: bi("正在试算…", "Calculating…"),
      failed: bi("试算未完成，请检查参数或简化计算。", "Could not complete the estimate. Check the inputs or simplify the calculation."),
    }}
    resetLabel={bi("重置", "Reset")}
    actionLabel={bi("将选择加入草稿", "Add selection to draft")}
    onAction={value => composer()?.appendSelection([value.title, ...value.choices].join("\n"))}
    onAsk={question => composer()?.appendSelection(question)}
  /></ReplyBoundary>;
}

const colors = new Map<string, Tok[][] | null>();

/** 颜色由 Go 来分；翻回看过的回复时直接用上次的结果。 */
async function colorsOf(lang: string, text: string) {
  const key = `${lang}\n${text}`;
  let lines = colors.get(key);
  if (lines === undefined) {
    lines = await Versta.highlightCode(lang, text);
    if (colors.size >= 100) colors.delete(colors.keys().next().value!);
    colors.set(key, lines);
  }
  return lines;
}

/** 对话里的回复：里面的文件链接相对于会话的文件夹，点了就在文件页打开。 */
function ChatReply(props: { text: string; streaming: boolean }) {
  return <MarkdownReply {...props} files />;
}

function MarkdownReply({ text, streaming, files = false }: { text: string; streaming: boolean; files?: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const drawn = useRef<Drawn>({ stable: "", nodes: 0 });
  const [blocks, setBlocks] = useState<HTMLElement[]>([]);
  useLayoutEffect(() => {
    const el = root.current!;
    const [stable, tail] = streaming ? splitStableMarkdown(text) : ["", text];
    drawReply(el, drawn.current, stable, tail, files ? toChatHTML : toHTML);
    const codes = Array.from(el.querySelectorAll<HTMLElement>("pre > code"));
    setBlocks((old) => (old.length === codes.length && old.every((c, i) => c === codes[i]) ? old : codes));
    const done = streaming ? el.childNodes[drawn.current.nodes] : null;
    for (const code of codes) {
      if (done && !(code.compareDocumentPosition(done) & Node.DOCUMENT_POSITION_FOLLOWING)) break; // 还在写
      const lang = /(?:^|\s)language-(\S+)/.exec(code.className)?.[1];
      if (!lang || code.dataset.lit) continue;
      const source = code.textContent ?? "";
      const ready = colors.get(`${lang}\n${source}`);
      if (ready !== undefined) lightUp(code, ready);
      else colorsOf(lang, source).then((lines) => { if (code.textContent === source) lightUp(code, lines); }, () => {});
    }
  }, [text, streaming, files]);
  return (
    <div
      className="a m-in"
      onClick={(e) => {
        const link = (e.target as HTMLElement | null)?.closest<HTMLAnchorElement>("a[href]");
        if (!link) return;
        const { path, line } = link.dataset;
        const href = link.getAttribute("href");
        if (path) {
          e.preventDefault();
          act(Versta.openFileLink(path, Number(line) || 0));
        } else if (href && /^https?:\/\//i.test(href)) {
          e.preventDefault();
          act(Versta.openLink(href));
        }
      }}
    >
      <div ref={root} data-message-text={files || undefined} />
      {blocks.map((code, i) => createPortal(
        <CopyButton title={t.copyCode()} text={async () => code.textContent ?? ""} />, code.parentElement!, String(i)
      ))}
      {streaming && <span className="caret" />}
    </div>
  );
}
