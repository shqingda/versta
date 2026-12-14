import { useCan } from "../../hooks";
import { messages as t } from "../../locales";
import type { SettingsView } from "../../mygo";
import { bi } from "../../prefs";
import { Row, Segmented, Select, Toggle } from "@versta/ui";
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
        <Row title={t.maxConcurrent()}>
          <Select value={String(s.maxConcurrent ?? 0)} label={t.maxConcurrent()}
            options={[0, 1, 2, 3, 4, 6, 8, 12, 16].map(n => ({ id: String(n), name: n ? String(n) : t.unlimitedTasks() }))}
            onChange={(n) => save({ maxConcurrent: Number(n) })} />
        </Row>
        <Row
          title={bi("独立本机后台（常驻）", "Background Daemon")}
          sub={bi("默认关闭。开启后退出界面时任务、内置终端与定时任务在独立本机后台继续运行，重开自动接回。", "Off by default. Keep running tasks, terminals, and automations alive in a local background daemon when closing the window.")}
        >
          <Toggle on={!!s.backgroundDaemon} label={bi("独立本机后台（常驻）", "Background Daemon")} onChange={(backgroundDaemon) => save({ backgroundDaemon })} />
        </Row>
        <Row
          title={bi("显示详略", "Detail Level")}
          sub={bi("控制工具步骤与思考过程在对话里的默认展开程度", "Controls how much tool activity and reasoning is expanded by default")}
        >
          <Segmented
            value={s.detail || "standard"}
            options={[
              { id: "compact", name: bi("简洁", "Compact") },
              { id: "standard", name: bi("标准", "Standard") },
              { id: "detailed", name: bi("详细", "Detailed") },
            ]}
            onChange={(detail) => save({ detail: detail === "standard" ? "" : detail })}
          />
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
