import { usePresence } from "@versta/ui";
import { redact } from "../../errors";

/** 测试报告里的一行：结果的记号有颜色，耗时退后。文字一个不改。 */
function Line({ text }: { text: string }) {
  const [, before = "", mark = "", rest = text, took = ""] = /^(\s*)([✓✔✗✘×])(\s.*?)(\(\d+(?:\.\d+)? ?m?s\))?$/.exec(text) ?? [];
  return <span>{before}{mark && <b className={mark === "✓" || mark === "✔" ? "add" : "del"}>{mark}</b>}{rest}{took && <i>{took}</i>}{"\n"}</span>;
}

/** 命令还在跑时，它最近的几行输出。跑完就收起来。 */
export function Tail({ text }: { text?: string }) {
  const tail = usePresence(text || null);
  if (!tail.shown) return null;
  const lines = redact(tail.shown);
  return (
    <div ref={tail.ref} className={`m-fold tail-slot ${tail.hidden ? "shut" : ""}`} inert={tail.hidden}>
      <div><div className={`tail ${lines.split("\n").length > 3 ? "more" : ""}`}><span>{lines.split("\n").map((line, i) => <Line key={i} text={line} />)}</span></div></div>
    </div>
  );
}
