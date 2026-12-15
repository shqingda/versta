import { useState } from "react";
import { act } from "../../actions";
import { useCan } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta, type SettingsView } from "../../mygo";
import { bi } from "../../prefs";
import { Button, Field, Row, Segmented, Select, Toggle } from "@versta/ui";
import { Group, save } from "./common";

const IDLE_PRESETS = new Set([-1, 0, 1, 5, 15, 30]);

export function General({ s }: { s: SettingsView }) {
  const can = useCan();
  const idleVal = s.daemonIdleMinutes ?? 0;
  const isPreset = IDLE_PRESETS.has(idleVal);
  const [customMode, setCustomMode] = useState(!isPreset);
  const [customText, setCustomText] = useState(!isPreset ? String(idleVal) : "60");
  const modeChanged = !!s.currentDaemonMode !== !!s.backgroundDaemon;
  const modeLabel = (on: boolean) => (on ? bi("独立后台", "Background Daemon") : bi("进程内模式", "In-process"));
  const idleSelectValue = customMode ? "custom" : String(idleVal === 5 ? 0 : idleVal);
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
      <Group head={bi("独立本机后台", "Background Daemon")}>
        <Row
          title={bi("运行模式", "Runtime Mode")}
          sub={
            modeChanged
              ? bi(
                  `当前：${modeLabel(!!s.currentDaemonMode)} · 下次启动：${modeLabel(!!s.backgroundDaemon)}（重启后生效）`,
                  `Current: ${modeLabel(!!s.currentDaemonMode)} · Next launch: ${modeLabel(!!s.backgroundDaemon)} (restart to apply)`
                )
              : bi(`当前：${modeLabel(!!s.currentDaemonMode)}`, `Current: ${modeLabel(!!s.currentDaemonMode)}`)
          }
        >
          {modeChanged && (
            <Button small onClick={() => act(Versta.restartApp())}>
              {bi("一键重启", "Restart Now")}
            </Button>
          )}
        </Row>
        <Row
          title={bi("独立本机后台（常驻）", "Background Daemon")}
          sub={bi("默认关闭。开启后关闭窗口时任务、内置终端与定时任务在独立后台继续运行，重开自动接回。", "Off by default. Keeps tasks, terminals, and automations running in a local background daemon when closing the window.")}
        >
          <Toggle on={!!s.backgroundDaemon} label={bi("独立本机后台（常驻）", "Background Daemon")} onChange={(backgroundDaemon) => save({ backgroundDaemon })} />
        </Row>
        <Row
          title={bi("完全空闲自动退出", "Idle Auto-Exit")}
          sub={bi("运行任务、待审批、存活终端或启用的定时任务会阻止退出；恢复活动自动重置计时。", "Running tasks, pending approvals, alive terminals, or enabled automations block exit; activity resets the timer.")}
        >
          <div style={{ display: "flex", gap: 6, alignItems: "center" }}>
            <Select
              value={idleSelectValue}
              label={bi("完全空闲自动退出", "Idle Auto-Exit")}
              options={[
                { id: "-1", name: bi("立即", "Immediate") },
                { id: "1", name: bi("1 分钟", "1 min") },
                { id: "0", name: bi("5 分钟（默认）", "5 min (Default)") },
                { id: "15", name: bi("15 分钟", "15 min") },
                { id: "30", name: bi("30 分钟", "30 min") },
                { id: "custom", name: bi("自定义…", "Custom…") },
              ]}
              onChange={(v) => {
                if (v === "custom") {
                  setCustomMode(true);
                  const n = Math.max(1, Math.min(1440, parseInt(customText, 10) || 60));
                  setCustomText(String(n));
                  save({ daemonIdleMinutes: n });
                } else {
                  setCustomMode(false);
                  save({ daemonIdleMinutes: Number(v) });
                }
              }}
            />
            {customMode && (
              <Field
                small
                value={customText}
                aria-label={bi("自定义空闲分钟数（1–1440）", "Custom idle minutes (1–1440)")}
                style={{ width: 72 }}
                onChange={(e) => {
                  const raw = e.target.value.replace(/[^\d]/g, "");
                  setCustomText(raw);
                  const n = parseInt(raw, 10);
                  if (n >= 1 && n <= 1440) save({ daemonIdleMinutes: n });
                }}
              />
            )}
          </div>
        </Row>
        {s.currentDaemonMode && (
          <Row
            title={bi("安全彻底退出", "Quit Daemon Completely")}
            sub={bi("同步停止任务、回收全部子进程并释放数据库锁，超时将报告残留。", "Synchronously stops tasks, reaps managed subprocesses, and releases DB locks; reports residue on timeout.")}
          >
            <Button small onClick={() => act(Versta.quitDaemon())}>
              {bi("彻底退出后台", "Quit Daemon")}
            </Button>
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
