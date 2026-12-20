import { act } from "../../actions";
import { Button } from "@versta/ui";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";
import type { InspectorView } from "../../mygo";

export function PullRequestActions({ insp }: { insp: InspectorView }) {
  return (
    <div className="pr-merge">
      <span className="grow ell" title={insp.prLink}>{insp.branch}</span>
      <Button small disabled={insp.merging} onClick={() => act(Versta.mergePR(insp.prLink!, insp.mergeHead!, "merge"))}>
        {bi("合并", "Merge")}
      </Button>
      <Button small disabled={insp.merging} onClick={() => act(Versta.mergePR(insp.prLink!, insp.mergeHead!, "squash"))}>
        {bi("压缩合并", "Squash Merge")}
      </Button>
    </div>
  );
}
