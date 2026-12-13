import { useCan } from "../../hooks";
import { messages as t } from "../../locales";
import type { SettingsView } from "../../mygo";
import { Row, Segmented, Select, Toggle } from "../Controls";
import { Group, save } from "./common";

export function General({ s }: { s: SettingsView }) {
  const can = useCan();
  return (
    <>
      <Group head={t.language()}>
        <Row title={t.language()}>
          <Select value={s.language} options={s.languages} label={t.language()} onChange={(language) => save({ language })} />
        </Row>
      </Group>
      <Group head={t.input()}>
        <Row title={t.returnKeySetting()} sub={s.returnKey === "newline" ? t.returnBreaksNote() : t.returnSendsNote()}>
          <Select value={s.returnKey} options={s.returnKeys} onChange={(returnKey) => save({ returnKey })} />
        </Row>
        {can("steer") && (
          <Row title={t.whileRunning()} sub={t.whileRunningNote()}>
            <Segmented
              value={s.enterSteers ? "steer" : "queue"}
              options={[
                { id: "queue", name: t.queueIt() },
                { id: "steer", name: t.steerIt() },
              ]}
              onChange={(v) => save({ enterSteers: v === "steer" })}
            />
          </Row>
        )}
        {can("suggest") && (
          <Row title={t.promptSuggestions()} sub={t.suggestionsNote()}>
            <Toggle on={s.suggestions} label={t.promptSuggestions()} onChange={(suggestions) => save({ suggestions })} />
          </Row>
        )}
      </Group>
      <Group head={t.notifications()}>
        <Row title={t.notifyWhen()}>
          <Select
            value={s.notifyWhen}
            options={[
              { id: "", name: t.notifyInBackground() },
              { id: "always", name: t.notifyAlways() },
              { id: "never", name: t.notifyNever() },
            ]}
            onChange={(notifyWhen) => save({ notifyWhen })}
          />
        </Row>
        <Row title={t.notifyWaitSetting()}>
          <Toggle on={s.notifyWait} label={t.notifyWaitSetting()} onChange={(notifyWait) => save({ notifyWait })} />
        </Row>
        <Row title={t.notifyDoneSetting()}>
          <Toggle on={s.notifyDone} label={t.notifyDoneSetting()} onChange={(notifyDone) => save({ notifyDone })} />
        </Row>
        <Row title={t.notifyFailSetting()}>
          <Toggle on={s.notifyFail} label={t.notifyFailSetting()} onChange={(notifyFail) => save({ notifyFail })} />
        </Row>
        <Row title={t.dockBadge()}>
          <Toggle on={s.badge} label={t.dockBadge()} onChange={(badge) => save({ badge })} />
        </Row>
      </Group>
      <Group head={t.running()}>
        <Row title={t.preventSleep()} sub={t.sleepNote()}>
          <Toggle on={s.preventSleep} label={t.preventSleep()} onChange={(preventSleep) => save({ preventSleep })} />
        </Row>
      </Group>
    </>
  );
}
