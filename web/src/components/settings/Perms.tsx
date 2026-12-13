import { Minus } from "lucide-react";
import { messages as t } from "../../locales";
import type { SettingsView } from "../../mygo";
import { Choices, Row } from "../Controls";
import { Group, save } from "./common";

export function Perms({ s }: { s: SettingsView }) {
  const modes = [
    { id: "ask", name: t.modeAsk(), sub: t.modeAskSub() },
    { id: "auto", name: t.modeAuto(), sub: t.modeAutoSub() },
    { id: "full", name: t.modeFullAccess(), sub: t.modeFullWarn(), warn: true },
  ];
  return (
    <>
      <Group head={t.newSessionPermissions()} foot={t.modeFoot()}>
        <Choices aria-label={t.newSessionPermissions()}>
          {modes.map((m) => (
            <button key={m.id} className="fr" style={{ width: "100%", textAlign: "left" }} role="radio" aria-checked={s.mode === m.id} onClick={() => save({ mode: m.id })}>
              <span className="radio" aria-checked={s.mode === m.id} />
              <div className="grow">
                <div className={`t ${m.warn ? "danger" : ""}`}>{m.name}</div>
                <div className={`s ${m.warn ? "danger" : ""}`}>{m.sub}</div>
              </div>
            </button>
          ))}
        </Choices>
      </Group>
      <Group head={t.alwaysAllowed()} foot={t.alwaysAllowedFoot()}>
        {s.rules.length === 0 ? (
          <Row title={<span className="l2">{t.noRules()}</span>} />
        ) : (
          s.rules.map((r) => (
            <Row key={r.index} title={r.text}>
              <span className="hov">
                <button className="rm" title={t.removeServer()} onClick={() => save({ removeRule: r.index })}>
                  <Minus />
                </button>
              </span>
            </Row>
          ))
        )}
      </Group>
    </>
  );
}
