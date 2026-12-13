import { memo, useEffect, useRef, useState } from "react";
import { CaseSensitive, ChevronDown, ChevronUp, Regex, WholeWord, X } from "lucide-react";
import { act } from "../actions";
import { composing } from "../keys";
import { messages as t } from "../locales";
import { type FileMatch, type FileMatches, type FilePreview, type Tok, Versta } from "../mygo";
import { findInFile } from "../shortcuts";
import { Code, marked } from "./Code";
import { Reply } from "./Reply";
import { Field, IconButton } from "./UI";

const none: FileMatches = { matches: [] };

/** FileView is the text of a file, to read, copy and search; changing it is up to the user's editor. */
export function FileView({ file }: { file: FilePreview }) {
  const view = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [how, setHow] = useState({ matchCase: false, word: false, pattern: false });
  const [found, setFound] = useState(none);
  const [at, setAt] = useState(0);
  const rendered = file.markdown && !file.source;

  useEffect(() => {
    if (!open || rendered || !query) return setFound(none);
    let live = true;
    act(Versta.findInFile(file.path, query, how.matchCase, how.word, how.pattern).then((m) => {
      if (live) setFound(m);
    }));
    return () => { live = false; };
  }, [open, rendered, query, how, file.path, file.lines]);

  const count = found.matches.length;
  const now = found.matches[Math.min(at, count - 1)];
  useEffect(() => {
    view.current?.querySelector("mark.now")?.scrollIntoView({ block: "center", inline: "nearest" });
  }, [now]);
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
        // ⌘A takes the file, not the whole window.
        if (!e.metaKey || e.key !== "a") return;
        e.preventDefault();
        getSelection()?.selectAllChildren(e.currentTarget);
      }}>
        {file.note && <div className="fnote l2">{file.note}</div>}
        {rendered ? (
          <article className="markdown-file">
            <Reply text={file.lines.join("\n")} streaming={false} />
          </article>
        ) : (
          <div className="idiff code">
            {file.lines.map((l, i) => (
              <Line key={i} n={i + 1} text={l} toks={file.toks?.[i]} hits={spans(byLine.get(i))} now={now?.line === i ? now.start : -1} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

/** spans packs a line's hits into a string, so that a line with the same ones does not draw again. */
const spans = (hits?: FileMatch[]) => hits?.map((m) => `${m.start}-${m.end}`).join() ?? "";

const Line = memo(function Line({ n, text, toks, hits, now }: { n: number; text: string; toks?: Tok[] | null; hits: string; now: number }) {
  return (
    <div className="dl">
      <span className="n">{n}</span>
      <span>{hits ? marked(text, toks, hits.split(",").map((h) => h.split("-").map(Number) as [number, number]), now) : <Code text={text} toks={toks} />}{!text && <br />}</span>
    </div>
  );
});
