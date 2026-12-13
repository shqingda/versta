import { Plus, RefreshCw } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type SettingsView, Versta } from "../../mygo";
import { Row, Select, Toggle } from "../Controls";
import { Button, IconButton } from "../UI";
import { Group, save } from "./common";

export function Engines({ s }: { s: SettingsView }) {
  return (
    <>
      <Group foot={t.engineNote()}>
        <Row title={t.engineDefault()}>
          <Select value={s.defaultEngine} options={s.engineOptions} onChange={defaultEngine => save({ defaultEngine })} />
        </Row>
      </Group>
      <Group head={t.engineExternal()} foot={t.engineHint()}>
        {s.engines?.map(a => (
          <Row key={a.id} title={a.name} sub={<span className="ell" style={{ display: "block" }} title={a.path}>{a.path}</span>}>
            {a.id === "codex" && <Button small onClick={() => act(Versta.chooseEngine(a.id))}>{t.engineChoose()}</Button>}
            <Toggle on={a.enabled} label={a.name} disabled={!a.found && !a.enabled} onChange={on => act(Versta.enableEngine(a.id, on))} />
          </Row>
        ))}
        <Row title={<button className="popup" onClick={() => act(Versta.chooseEngine("acp"))}><Plus />{t.engineAdd()}</button>}>
          <IconButton title={t.engineRefresh()} onClick={() => act(Versta.refreshEngines())}><RefreshCw /></IconButton>
        </Row>
      </Group>
      <button className="popup" onClick={() => act(Versta.openLink("https://agentclientprotocol.com/get-started/registry"))}>{t.engineRegistry()}</button>
    </>
  );
}
