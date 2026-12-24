import { memo, useMemo, useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type RefObject } from "react";
import { CaseSensitive, ChevronDown, ChevronUp, Download, FolderOpen, Regex, SquareTerminal, WholeWord, X } from "lucide-react";
import { act } from "../actions";
import { composing } from "../keys";
import { messages as t } from "../locales";
import { type FileMatch, type FileMatches, type FileJump, type FilePreview, type Tok, Versta } from "../mygo";
import { bi } from "../prefs";
import { findInFile } from "../shortcuts";
import { Code, marked } from "./Code";
import { Preview } from "./Preview";
import { Reply } from "./LazyReply";
import { Field, IconButton } from "@versta/ui";

let jumped = 0; // 已经跳过的那次，切回来不再跳

const none: FileMatches = { matches: [] };

/** FileView is the text of a file, to read, copy and search; changing it is up to the user's editor. */
export function FileView({ file, jump }: { file: FilePreview; jump?: FileJump | null }) {
  const view = useRef<HTMLDivElement>(null);
  // Defer syntax spans while a selection still owns the plain text nodes.
  const [tokens, setTokens] = useState(file.toks);
  const text = useMemo(() => file.lines.join("\n"), [file.lines]);
  const previous = useRef(text);
  useLayoutEffect(() => {
    const apply = () => {
      const sel = getSelection();
      if (previous.current === text && sel && !sel.isCollapsed && (view.current?.contains(sel.anchorNode) || view.current?.contains(sel.focusNode))) return;
      previous.current = text;
      setTokens(file.toks);
    };
    apply();
    document.addEventListener("selectionchange", apply);
    return () => document.removeEventListener("selectionchange", apply);
  }, [text, file.toks]);
  const field = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [how, setHow] = useState({ matchCase: false, word: false, pattern: false });
  const [found, setFound] = useState(none);
  const [at, setAt] = useState(0);
  const rendered = (file.markdown || file.html || !!file.imageData && /\.svg$/i.test(file.path)) && !file.source;

  useEffect(() => {
    if (!open || rendered || !query) return setFound(none);
    let live = true;
    act(Versta.findInFile(file.path, query, how.matchCase, how.word, how.pattern).then((m) => {
      if (live) setFound(m);
    }));
    return () => { live = false; };
  }, [open, rendered, query, how, file.path, text]);

  const caret = useCaret(view);
  const count = found.matches.length;
  const now = found.matches[Math.min(at, count - 1)];
  useEffect(() => {
    view.current?.querySelector("mark.now")?.scrollIntoView({ block: "center", inline: "nearest" });
  }, [now]);
  useEffect(() => {
    if (!jump || jump.path !== file.path || jump.rev === jumped || rendered || !text) return;
    const line = view.current?.querySelectorAll<HTMLElement>(".idiff > .dl")[Math.min(jump.line, file.lines.length) - 1];
    if (!line) return;
    jumped = jump.rev;
    line.scrollIntoView({ block: "center", inline: "nearest" });
    getSelection()?.collapse(line.lastElementChild, 0); // 光标停在这一行，整行跟着标出来
  }, [jump, file.path, text, rendered]); // eslint-disable-line react-hooks/exhaustive-deps
  const step = (by: number) => count && setAt((Math.min(at, count - 1) + by + count) % count);
  const close = () => {
    setOpen(false);
    view.current?.focus();
  };

  useEffect(() => findInFile.listen((key) => {
    if (key === "find-next") return step(1);
    if (key === "find-previous") return step(-1);
    // Only its source has lines to point at.
    if (rendered) act(Versta.showMarkdownSource(file.path, true));
    const picked = getSelection()?.toString() ?? "";
    if (picked && !picked.includes("\n") && view.current?.contains(getSelection()!.anchorNode)) {
      setQuery(picked);
      setAt(0);
    }
    setOpen(true);
    requestAnimationFrame(() => field.current?.select());
  }));

  const byLine = new Map<number, FileMatch[]>();
  for (const m of found.matches) byLine.set(m.line, [...(byLine.get(m.line) ?? []), m]);
  const toggle = (key: keyof typeof how, title: string, icon: React.ReactNode) => (
    <IconButton title={title} aria-pressed={how[key]} onClick={() => { setHow({ ...how, [key]: !how[key] }); setAt(0); }}>{icon}</IconButton>
  );
  return (
    <div className="fcol">
      {open && (
        <div className="file-find" role="search" onKeyDown={(e) => {
          if (e.key !== "Escape" || composing(e.nativeEvent)) return;
          e.stopPropagation();
          close();
        }}>
          <span className="query">
            <Field ref={field} autoFocus value={query} placeholder={t.findInFile()} aria-label={t.findInFile()} aria-invalid={found.bad || undefined} spellCheck={false}
              onChange={(e) => { setQuery(e.target.value); setAt(0); }}
              onKeyDown={(e) => {
                if (e.key !== "Enter" || composing(e.nativeEvent)) return;
                e.preventDefault();
                step(e.shiftKey ? -1 : 1);
              }} />
            {toggle("matchCase", t.matchCase(), <CaseSensitive />)}
            {toggle("word", t.matchWord(), <WholeWord />)}
            {toggle("pattern", t.matchPattern(), <Regex />)}
          </span>
          <span className="steps">
            <span className="l2 tnum" role="status">
              {found.bad ? t.badPattern() : query ? `${count && Math.min(at, count - 1) + 1}/${count}${found.more ? "+" : ""}` : ""}
            </span>
            <IconButton title={t.findPrevious() + " ⇧↩"} disabled={!count} onClick={() => step(-1)}><ChevronUp /></IconButton>
            <IconButton title={t.findNext() + " ↩"} disabled={!count} onClick={() => step(1)}><ChevronDown /></IconButton>
            <IconButton title={t.closeFind() + " esc"} onClick={close}><X /></IconButton>
          </span>
        </div>
      )}
      <div className="fview" ref={view} tabIndex={0} role="region" aria-label={file.path} onKeyDown={(e) => {
        if (moveCaret(e)) return e.preventDefault();
        // ⌘A takes the file, not the whole window.
        if (!e.metaKey || e.key !== "a") return;
        e.preventDefault();
        getSelection()?.selectAllChildren(e.currentTarget);
      }}>
        {file.note && <div className="fnote l2">{file.note} {file.failed &&
          <button className="link" onClick={() => act(Versta.reloadFiles())}>{bi("重试", "Retry")}</button>}</div>}
        {file.imageData ? (
          <div className="image-file">
            <div className="image-tools">
              <IconButton title={bi("另存副本", "Save Copy")} onClick={() => act(Versta.saveFileCopy(file.path))}><Download /></IconButton>
              <IconButton title={t.revealInFinder()} onClick={() => act(Versta.revealInFinder(file.path))}><FolderOpen /></IconButton>
              <IconButton title={bi("在此目录开终端", "Open Terminal Here")} onClick={() => act(Versta.openTerminalIn(file.path))}><SquareTerminal /></IconButton>
            </div>
            <div className="image-room"><Preview fill image={file.imageData} title={file.path} /></div>
          </div>
        ) : rendered && file.html ? <Preview fill html={text} title={file.path} /> : rendered ? (
          <article className="markdown-file">
            <Reply text={text} streaming={false} />
          </article>
        ) : (
          <div className="idiff code">
            {file.lines.map((l, i) => (
              <Line key={i} n={i + 1} text={l} toks={tokens?.[i]} hits={spans(byLine.get(i))} now={now?.line === i ? now.start : -1} on={caret?.line === i} />
            ))}
            {caret && <i key={`${caret.top}:${caret.left}`} className="fcaret" style={{ top: caret.top, left: caret.left, height: caret.height }} aria-hidden />}
          </div>
        )}
      </div>
    </div>
  );
}

type Caret = { line: number; top: number; left: number; height: number };

/**
 * useCaret is where the text was clicked. A browser shows no caret in text
 * that cannot be changed, so it is drawn at the selection.
 */
function useCaret(view: RefObject<HTMLElement | null>) {
  const [caret, setCaret] = useState<Caret | null>(null);
  useEffect(() => {
    const follow = () => {
      const picked = getSelection();
      const at = picked?.focusNode;
      const line = (at instanceof Element ? at : at?.parentElement)?.closest<HTMLElement>(".dl");
      if (!picked?.isCollapsed || !line || !view.current?.contains(line)) return setCaret(null);
      const box = line.parentElement!;
      const from = box.getBoundingClientRect();
      const text = line.lastElementChild!.getBoundingClientRect();
      const r = focusRect(picked)!;
      setCaret({ line: [...box.children].indexOf(line), top: r.top - from.top, left: Math.max(r.left, text.left) - from.left, height: r.height });
    };
    document.addEventListener("selectionchange", follow);
    return () => document.removeEventListener("selectionchange", follow);
  }, [view]);
  return caret;
}

/** focusRect is where the moving end of a selection is. */
function focusRect(picked: Selection) {
  const at = picked.focusNode!;
  const range = document.createRange();
  range.setStart(at, picked.focusOffset);
  const [r] = range.getClientRects();
  if (r) return r;
  // An empty line has no text to measure.
  const line = (at instanceof Element ? at : at.parentElement)?.closest(".dl")?.lastElementChild?.getBoundingClientRect();
  return line && new DOMRect(line.left, line.top + 2, 0, line.height - 4);
}

/** moveCaret has the arrow keys move the caret as in an editor, and ⇧ select. */
function moveCaret(e: KeyboardEvent<HTMLElement>) {
  const way = { ArrowLeft: "left", ArrowRight: "right", ArrowUp: "up", ArrowDown: "down" }[e.key];
  const picked = getSelection();
  if (!way || e.ctrlKey || !picked?.focusNode || !e.currentTarget.contains(picked.focusNode) || !e.currentTarget.querySelector(".dl")) return false;
  const upright = way === "up" || way === "down";
  const by = e.metaKey ? (upright ? "documentboundary" : "lineboundary") : upright ? "line" : e.altKey ? "word" : "character";
  picked.modify(e.shiftKey ? "extend" : "move", way === "up" ? "backward" : way === "down" ? "forward" : way, by);
  const r = focusRect(picked);
  const v = e.currentTarget.getBoundingClientRect();
  const past = (from: number, to: number, start: number, end: number) => Math.min(from - start, 0) || Math.max(to - end, 0);
  if (r) e.currentTarget.scrollBy(past(r.left - 70, r.right + 20, v.left, v.right), past(r.top - 8, r.bottom + 16, v.top, v.bottom));
  return true;
}

/** spans packs a line's hits into a string, so that a line with the same ones does not draw again. */
const spans = (hits?: FileMatch[]) => hits?.map((m) => `${m.start}-${m.end}`).join() ?? "";

const Line = memo(function Line({ n, text, toks, hits, now, on }: { n: number; text: string; toks?: Tok[] | null; hits: string; now: number; on: boolean }) {
  return (
    <div className={on ? "dl on" : "dl"}>
      <span className="n">{n}</span>
      <span>{hits ? marked(text, toks, hits.split(",").map((h) => h.split("-").map(Number) as [number, number]), now) : <Code text={text} toks={toks} />}{!text && <br />}</span>
    </div>
  );
});
