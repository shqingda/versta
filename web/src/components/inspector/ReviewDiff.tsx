import { RotateCcw } from "lucide-react";
import { createContext, useContext } from "react";
import { act } from "../../actions";
import { PanelContent } from "../../hooks";
import { messages as t } from "../../locales";
import { type ChangedFile, type DiffLine, type FileDiff, Versta } from "../../mygo";
import { Code } from "../Code";
import { IconButton } from "@versta/ui";

/** 当前审查的文件和写意见的方法。差异里的行号和撤销按钮藏得很深，用 context 免去逐层传递。 */
export const Review = createContext<{ file: ChangedFile; comment: (side: string, line: number) => void } | null>(null);

export function Unified({ diff }: { diff: FileDiff }) {
  return (
    <div className="idiff">
      {diff.hunks.map((h, i) => (
        <div key={i}>
          {i > 0 && <div className="gap" />}
          <HunkBar header={h.header} />
          {h.lines.map((l, j) => (
            <Line key={j} l={l} />
          ))}
        </div>
      ))}
    </div>
  );
}

/** 左右对照：删除的行对着替换它的新增行，数量不等时另一侧留空。 */
export function SplitDiff({ diff }: { diff: FileDiff }) {
  return (
    <div className="idiff beside">
      {diff.hunks.map((h, i) => {
        const rows: [DiffLine | null, DiffLine | null][] = [];
        let dels: DiffLine[] = [];
        let adds: DiffLine[] = [];
        const pair = () => {
          for (let k = 0; k < Math.max(dels.length, adds.length); k++) rows.push([dels[k] ?? null, adds[k] ?? null]);
          dels = [];
          adds = [];
        };
        for (const l of h.lines) {
          if (l.kind === "del") dels.push(l);
          else if (l.kind === "add") adds.push(l);
          else {
            pair();
            rows.push([l, l]);
          }
        }
        pair();
        return (
          <div key={i}>
            {i > 0 && <div className="gap" />}
          <HunkBar header={h.header} />
            {rows.map(([a, b], j) => (
              <div key={j} className="srow">
                <Half l={a} side="old" />
                <Half l={b} side="new" />
              </div>
            ))}
          </div>
        );
      })}
    </div>
  );
}

function Line({ l }: { l: DiffLine }) {
  const cls = l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : "";
  const mark = l.kind === "add" ? "+" : l.kind === "del" ? "-" : " ";
  return (
    <div className={`dl ${cls}`}>
      <NumberButton side={l.kind === "del" ? "old" : "new"} line={l.new || l.old} />
      <span className={l.kind === "add" ? "add" : l.kind === "del" ? "del" : "l3"}>{mark}</span>
      <span>
        <Code text={l.text} toks={l.toks} />
      </span>
    </div>
  );
}

function Half({ l, side }: { l: DiffLine | null; side: "old" | "new" }) {
  if (!l) return <div className="dl blank" />;
  const cls = l.kind === "add" ? "a2" : l.kind === "del" ? "d2" : "";
  return (
    <div className={`dl ${cls}`}>
      <NumberButton side={side} line={side === "old" ? l.old : l.new} />
      <span>
        <Code text={l.text} toks={l.toks} />
      </span>
    </div>
  );
}

function HunkBar({ header }: { header: string }) {
  const review = useContext(Review);
  const can = useContext(PanelContent)?.inspector?.canRevert;
  const file = review?.file;
  if (file?.selectHunks) return <label className="fh">
    <input type="checkbox" aria-label={t.commit() + " " + header}
      checked={!file.excluded && !file.skipped?.includes(header)}
      onChange={e => act(Versta.selectCommitHunk(file.abs, header, e.currentTarget.checked))} />
    <span className="mono l3">{header}</span>
  </label>;
  if (!review?.file.turnSeq || review.file.reverted || review.file.diff?.truncated || !can) return null;
  return <div className="fh">
    <span className="grow l3">{header}</span>
    <IconButton title={t.undoHunk()} onClick={() => act(Versta.undoChange(review.file.id, header))}><RotateCcw /></IconButton>
  </div>;
}

function NumberButton({ side, line }: { side: string; line?: number }) {
  const review = useContext(Review);
  return <button className="n" disabled={!line} title={t.addRemark()} aria-label={line ? t.addRemark() + " " + line : undefined} onClick={() => line && review?.comment(side, line)}>{line || ""}</button>;
}
