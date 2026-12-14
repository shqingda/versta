import { messages as t } from "../../locales";
import type { SettingsView } from "../../mygo";
import { Choices, Row, Segmented, Select, Toggle } from "@versta/ui";
import { Group, save } from "./common";

export function Look({ s }: { s: SettingsView }) {
  const themes = [
    { id: "", name: t.themeAuto(), pv: ["lt", "dk"] },
    { id: "light", name: t.themeLight(), pv: ["lt"] },
    { id: "dark", name: t.themeDark(), pv: ["dk"] },
  ];
  const accentNames: Record<string, () => string> = {
    "": () => t.accentDefault(),
    violet: () => t.accentViolet(),
    rose: () => t.accentRose(),
    amber: () => t.accentAmber(),
    green: () => t.accentGreen(),
    graphite: () => t.accentGraphite(),
  };
  return (
    <>
      <Group>
        <Choices className="thumbs" aria-label={t.appearance()}>
          {themes.map((th) => (
            <button key={th.id} className="th" role="radio" aria-checked={s.theme === th.id} onClick={() => save({ theme: th.id })}>
              <div className="pv">
                {th.pv.map((c) => (
                  <ThemePreview key={c} kind={c} />
                ))}
              </div>
              {th.name}
            </button>
          ))}
        </Choices>
        <Row title={t.sidebarStyle()}>
          <Segmented
            value={s.sidebar ?? ""}
            options={[
              { id: "", name: t.floatingSidebar() },
              { id: "flush", name: t.flushSidebar() },
            ]}
            onChange={(sidebar) => save({ sidebar })}
          />
        </Row>
        <Row title={t.glassEffect()} sub={t.glassNote()}>
          <Segmented
            value={s.glass}
            options={[
              { id: "", name: t.glassClear() },
              { id: "tinted", name: t.glassTinted() },
            ]}
            onChange={(glass) => save({ glass })}
          />
        </Row>
      </Group>
      <Group head={t.colorsHead()}>
        <Row title={t.accentColor()}>
          <Choices className="accents" aria-label={t.accentColor()}>
            {s.accents.map((a) => (
              <button
                key={a}
                role="radio"
                aria-checked={s.accent === a}
                aria-label={accentNames[a]?.() ?? a}
                title={accentNames[a]?.() ?? a}
                style={{ background: `var(--accent-${a || "blue"})` }}
                onClick={() => save({ accent: a })}
              />
            ))}
          </Choices>
        </Row>
      </Group>
      <Group>
        <Row title={t.codeTheme()} sub={t.codeThemeNote()}>
          <Select value={s.codeTheme} options={s.codeThemes} onChange={(codeTheme) => save({ codeTheme })} />
        </Row>
      </Group>
      <Group head={t.accessibility()} foot={t.lookFoot()}>
        <Row title={t.textSize()}>
          <Select
            value={s.textSize}
            options={[
              { id: "small", name: t.textSmall() },
              { id: "", name: t.textDefault() },
              { id: "large", name: t.textLarge() },
            ]}
            onChange={(textSize) => save({ textSize })}
          />
        </Row>
        <Row title={t.reduceTransparency()}>
          <Toggle on={s.reduceTransparency} label={t.reduceTransparency()} onChange={(reduceTransparency) => save({ reduceTransparency })} />
        </Row>
        <Row title={t.reduceMotion()}>
          <Toggle on={s.reduceMotion} label={t.reduceMotion()} onChange={(reduceMotion) => save({ reduceMotion })} />
        </Row>
      </Group>
    </>
  );
}

/** 外观选项里的小窗口示意图，lt 是浅色，dk 是深色。 */
function ThemePreview({ kind }: { kind: string }) {
  return (
    <span className={kind}>
      <span className="ps">
        <i className="ac" style={{ width: "80%" }} />
        <i style={{ width: "60%" }} />
        <i style={{ width: "70%" }} />
      </span>
      <span className="pm">
        <i className="ac" style={{ width: "45%" }} />
        <i style={{ width: "80%", alignSelf: "flex-start" }} />
        <i style={{ width: "60%", alignSelf: "flex-start" }} />
      </span>
    </span>
  );
}
