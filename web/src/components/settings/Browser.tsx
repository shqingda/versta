import { useState } from "react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type SettingsView, Versta } from "../../mygo";
import { ClearBrowsing } from "../ClearBrowsing";
import { Row } from "../Controls";
import { Button } from "../UI";
import { Group } from "./common";

export function Browser({ s }: { s: SettingsView }) {
  const [confirm, setConfirm] = useState(false);
  const [cleared, setCleared] = useState(false);
  return (
    <>
      <p className="lede">{t.browserLede()}</p>
      <Group head={t.downloadsHead()}>
        <Row title={t.downloadsTo()} sub={<span className="mono ell">{s.downloads}</span>}>
          <Button small onClick={() => act(Versta.chooseDownloads())}>
            {t.changeFolder()}
          </Button>
        </Row>
      </Group>
      <Group head={t.historyHead()} foot={cleared ? t.clearedNote() : s.tabs > 0 ? t.openTabs(s.tabs) : undefined}>
        <Row title={t.clearBrowserData()}>
          <Button small disabled={!s.canClear} onClick={() => setConfirm(true)}>
            {t.clearIt()}
          </Button>
        </Row>
      </Group>
      <ClearBrowsing open={confirm} onClose={() => setConfirm(false)} onDone={() => setCleared(true)} />
    </>
  );
}
