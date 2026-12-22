import { useState } from "react";
import { act } from "../../actions";
import { Button, Sheet, usePresence } from "@versta/ui";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import type { InspectorView } from "../../mygo";

type Merge = { strategy: "merge" | "squash"; url: string; head: string; branch: string };

export function PullRequestActions({ insp }: { insp: InspectorView }) {
  const [asked, setAsked] = useState<Merge | null>(null);
  const sheet = usePresence(asked);
  const x = sheet.shown;
  // 确认的是点下按钮时看到的那个版本，之后又有新提交时 Go 会拒绝。
  const ask = (strategy: Merge["strategy"]) => setAsked({ strategy, url: insp.prLink!, head: insp.mergeHead!, branch: insp.branch ?? "" });
  const name = (strategy: Merge["strategy"]) => (strategy === "squash" ? bi("压缩合并", "Squash Merge") : bi("合并", "Merge"));
  const title = x ? bi(`${name(x.strategy)}“${x.branch}”的拉取请求？`, `${name(x.strategy)} the Pull Request of “${x.branch}”?`) : "";
  return (
    <div className="pr-merge">
      <span className="grow ell" title={insp.prLink}>{insp.branch}</span>
      <Button small disabled={insp.merging} onClick={() => ask("merge")}>{name("merge")}</Button>
      <Button small disabled={insp.merging} onClick={() => ask("squash")}>{name("squash")}</Button>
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
