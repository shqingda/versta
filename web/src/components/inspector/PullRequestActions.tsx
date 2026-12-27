import { GitMerge, MessageSquare, X } from "lucide-react";
import { type ReactNode, useState } from "react";
import { act } from "../../actions";
import { Button, Sheet, usePresence } from "@versta/ui";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import type { InspectorView } from "../../mygo";

type Merge = { strategy: "merge" | "squash"; url: string; head: string; branch: string };

/** 打开着的 PR：没过的检查、冲突和审查意见可以交给 Agent，都好了就合并。 */
export function PullRequestActions({ insp, primary }: { insp: InspectorView; primary: boolean }) {
  const [asked, setAsked] = useState<Merge | null>(null);
  const sheet = usePresence(asked);
  const x = sheet.shown;
  // 确认的是点下按钮时看到的那个版本，之后又有新提交时 Go 会拒绝。
  const ask = (strategy: Merge["strategy"]) => setAsked({ strategy, url: insp.prLink!, head: insp.mergeHead!, branch: insp.branch ?? "" });
  const name = (strategy: Merge["strategy"]) => (strategy === "squash" ? bi("压缩合并", "Squash Merge") : bi("合并", "Merge"));
  const title = x ? bi(`${name(x.strategy)}“${x.branch}”的拉取请求？`, `${name(x.strategy)} the Pull Request of “${x.branch}”?`) : "";
  const failed = insp.prFailed ?? [];
  const notes = insp.prNotes ?? [];
  const count = failed.length + notes.length + (insp.prConflict ? 1 : 0);
  const open = count > 0;
  if (!insp.mergeHead && !open) return null;
  return (
    <div className="pr-card">
      <div className="pr-merge">
        <span className="grow ell" title={insp.prLink}>{open ? t.prOpenItems(count) : insp.branch}</span>
        {insp.mergeHead && !insp.prConflict && <>
          <Button small disabled={insp.merging} onClick={() => ask("merge")}>{name("merge")}</Button>
          <Button small disabled={insp.merging} onClick={() => ask("squash")}>{name("squash")}</Button>
        </>}
        {open && (
          <Button small primary={primary} disabled={!insp.canFixPR || insp.fixingPR} onClick={() => act(Versta.fixPR())}>
            {insp.fixingPR ? <span className="spin" /> : t.prFix()}
          </Button>
        )}
      </div>
      {open && (
        <div className="pr-items">
          {insp.prConflict && <Item icon={<GitMerge className="danger" />} name={t.prConflict(insp.base ?? "")} url={insp.prLink} />}
          {failed.map((c, i) => <Item key={"c" + i} icon={<X className="danger" />} name={c.name} url={c.url} />)}
          {notes.map((n, i) => (
            <Item key={"n" + i} icon={<MessageSquare />} name={n.text} url={n.url}
              sub={[n.author, n.outside ? t.prOutside() : "", n.path ? n.path.split("/").pop() + (n.line ? ":" + n.line : "") : ""].filter(Boolean).join("  ")} />
          ))}
        </div>
      )}
      {x && (
        <Sheet ref={sheet.ref} hidden={sheet.hidden} onDismiss={() => setAsked(null)} role="alertdialog" aria-label={title}>
          <h3>{title}</h3>
          <p className="sel">{x.url}</p>
          <div className="sbtns">
            <Button autoFocus onClick={() => setAsked(null)}>{t.cancel()}</Button>
            <Button primary onClick={() => { setAsked(null); act(Versta.mergePR(x.url, x.head, x.strategy)); }}>{name(x.strategy)}</Button>
          </div>
        </Sheet>
      )}
    </div>
  );
}

/** 一项没解决的事，点开是它在 GitHub 上的页面。 */
function Item({ icon, name, sub, url }: { icon: ReactNode; name: string; sub?: string; url?: string }) {
  return (
    <button className="pr-item" title={name} disabled={!url} onClick={() => act(Versta.openLink(url!))}>
      {icon}
      <span className="grow ell">{name}</span>
      {sub && <span className="l2 ell sub">{sub}</span>}
    </button>
  );
}
