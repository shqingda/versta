import { useState } from "react";
import { Plus, RefreshCw } from "lucide-react";
import { act } from "../../actions";
import { messages as t } from "../../locales";
import { type RegistryAgent, type SettingsView, Versta } from "../../mygo";
import { Sheet, Field, Button, IconButton, Row, Select, Toggle } from "@versta/ui";
import { Group, save } from "./common";

export function Engines({ s }: { s: SettingsView }) {
  const [directory, setDirectory] = useState(false);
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
      <button className="popup" onClick={() => setDirectory(true)}>{t.engineRegistry()}</button>
      {directory && <Registry close={() => setDirectory(false)} />}
    </>
  );
}

function Registry({ close }: { close: () => void }) {
  const [agents, setAgents] = useState<RegistryAgent[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [query, setQuery] = useState("");
  const load = async () => {
    setBusy(true);
    setError("");
    try {
      setAgents(await Versta.acpRegistry());
    } catch (e) {
      setError(String(e).includes("Offline demo") ? t.registryOffline() : String(e));
    } finally {
      setBusy(false);
    }
  };
  const matches = agents?.filter(a => [a.id, a.name, a.description].join(" ").toLowerCase().includes(query.trim().toLowerCase()));
  return (
    <Sheet wide className="task-sheet" aria-label={t.engineRegistry()} onDismiss={close}>
      <h4>{t.engineRegistry()}</h4>
      <p>{t.registryNote()}</p>
      <div className="fr">
        <button className="popup grow" onClick={() => act(Versta.openLink("https://agentclientprotocol.com/get-started/registry"))}>agentclientprotocol.com ↗</button>
        <Button disabled={busy} onClick={load}>{busy ? t.loading() : t.registryLoad()}</Button>
      </div>
      {error && <p role="alert">{error}</p>}
      {agents && <Field type="search" aria-label={t.search()} placeholder={t.search()} value={query} onChange={e => setQuery(e.target.value)} />}
      <div className="task-scroll">
        {matches?.length === 0 && <p>{t.registryEmpty()}</p>}
        {matches?.map(a => <div key={a.id} className="task-run">
          <strong>{a.name}</strong> · {a.version}
          {a.repository && <> · <button title={a.repository} onClick={() => act(Versta.openLink(a.repository))}>{t.registrySource()} ↗</button></>}
          <p>{a.description}</p>
        </div>)}
      </div>
      <div className="sbtns">
        <Button onClick={() => { close(); act(Versta.chooseEngine("acp")); }}>{t.engineAdd()}</Button>
        <Button primary onClick={close}>{t.close()}</Button>
      </div>
    </Sheet>
  );
}
