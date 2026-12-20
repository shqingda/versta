import { DiffPreview } from "./Preview";
import type { FileDiff, Tok } from "../mygo";

/** Code is a line of code in the code theme's colors; Go cut it into runs. */
export function Code({ text, toks }: { text: string; toks?: Tok[] | null }) {
  if (!toks?.length) return <>{text}</>;
  return (
    <>
      {toks.map((k, i) => (k.k ? <span key={i} className={`tk-${k.k}`}>{k.t}</span> : k.t))}
    </>
  );
}

/** marked is a line of code with the hits of a search marked, the one starting at now as the current one. */
export function marked(text: string, toks: Tok[] | null | undefined, hits: [number, number][], now: number) {
  const out: React.ReactNode[] = [];
  let at = 0;
  for (const { k, t } of toks?.length ? toks : [{ k: "", t: text }]) {
    const end = at + t.length;
    const runs: React.ReactNode[] = [];
    let from = at;
    for (const [start, stop] of hits) {
      const a = Math.max(start, from);
      const b = Math.min(stop, end);
      if (a >= b) continue;
      runs.push(text.slice(from, a), <mark key={a} className={start === now ? "now" : undefined}>{text.slice(a, b)}</mark>);
      from = b;
    }
    runs.push(text.slice(from, end));
    out.push(<span key={at} className={k ? `tk-${k}` : undefined}>{runs}</span>);
    at = end;
  }
  return out;
}

/** Diff shows a file's hunks as Go cut them. */
export function Diff({ diff }: { diff: FileDiff }) {
  return (
    <DiffPreview diff={diff} title={diff.path}>
    <div className="out diff">
      {diff.note && <div className="hh">{diff.note}</div>}
      {diff.hunks.map((h, i) => (
        <div key={i}>
          {i > 0 && <div className="gap" />}
          {h.lines.map((l, j) => (
            <div key={j} className={`dl ${l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : ""}`}>
              <span className="n">{l.kind === "add" ? l.new : l.old}</span>
              <span className={l.kind === "add" ? "add" : l.kind === "del" ? "del" : "l3"}>
                {l.kind === "add" ? "+" : l.kind === "del" ? "-" : " "}
              </span>
              <span>
                <Code text={l.text} toks={l.toks} />
              </span>
            </div>
          ))}
        </div>
      ))}
      {(diff.truncated ?? 0) > 0 && <div className="hh">… {diff.truncated}</div>}
    </div>
    </DiffPreview>
  );
}
