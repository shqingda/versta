import { usePresence } from "@versta/ui";
import { redact } from "../../errors";

/** 命令还在跑时，它最近的几行输出。跑完就收起来。 */
export function Tail({ text }: { text?: string }) {
  const tail = usePresence(text || null);
  if (!tail.shown) return null;
  const lines = redact(tail.shown);
  return (
    <div ref={tail.ref} className={`m-fold tail-slot ${tail.hidden ? "shut" : ""}`} inert={tail.hidden}>
      <div><div className={`tail ${lines.split("\n").length > 3 ? "more" : ""}`}><span>{lines}</span></div></div>
    </div>
  );
}
