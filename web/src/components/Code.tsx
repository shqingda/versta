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

/** Diff shows a file's hunks as Go cut them. */
export function Diff({ diff }: { diff: FileDiff }) {
  return (
    <div className="out diff">
      {diff.note && <div className="hh">{diff.note}</div>}
      {diff.hunks.map((h, i) => (
        <div key={i}>
          <div className="hh">{h.header}</div>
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
  );
}
