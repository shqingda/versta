import { Plus, RefreshCw } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type SettingsView, Versta } from "../../mygo";
import { Button, IconButton, Row, Select, Toggle } from "@versta/ui";
import { Group, save } from "./common";

export function Engines({ s }: { s: SettingsView }) {
  return (
    <>
      <Group foot={t.engineNote()}>
        <Row title={t.engineDefault()}>
          <Select style={{ minWidth: 160 }} value={s.defaultEngine} options={s.engineOptions} onChange={defaultEngine => save({ defaultEngine })} />
        </Row>
      </Group>
      <Group head={t.engineExternal()} foot={t.engineHint()}>
        {s.engines?.map(a => (
          <Row
            key={a.id}
            title={a.version ? `${a.name} · ${a.version}` : a.name}
            sub={
              <span className="ell" style={{ display: "block" }} title={a.path}>
                {a.path}
                {!!a.caps?.length && ` · ${a.caps.join(", ")}`}
              </span>
            }
          >
            {(a.id === "codex" || a.id === "grok" || a.id === "pi" || a.id === "opencode") && (
              <Button small onClick={() => act(Versta.chooseEngine(a.id))}>{t.engineChoose()}</Button>
            )}
            <Toggle on={a.enabled} label={a.name} disabled={!a.found && !a.enabled} onChange={on => act(Versta.enableEngine(a.id, on))} />
          </Row>
        ))}
        <Row title={<button className="popup" onClick={() => act(Versta.chooseEngine("acp"))}><Plus />{t.engineAdd()}</button>}>
          <IconButton title={t.engineRefresh()} onClick={() => act(Versta.refreshEngines())}><RefreshCw /></IconButton>
        </Row>
      </Group>
      <Group foot={t.protocolLogNote()}>
        <Row title={t.protocolLog()}>
          {s.protocolLog && <Button small onClick={() => act(Versta.showProtocolLogs())}>{t.protocolLogShow()}</Button>}
          <Toggle on={s.protocolLog} label={t.protocolLog()} onChange={(protocolLog) => save({ protocolLog })} />
        </Row>
      </Group>
      <button className="popup" onClick={() => act(Versta.openLink("https://agentclientprotocol.com/get-started/registry"))}>{t.engineRegistry()}</button>
    </>
  );
}
