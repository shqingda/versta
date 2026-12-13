import { terminalFont } from "../../fonts";
import { messages as t } from "../../locales";
import type { SettingsView } from "../../mygo";
import { Row, Segmented, Select, Toggle } from "../Controls";
import { FontPicker } from "../FontPicker";
import { Group, save } from "./common";

export function TerminalSettings({ s }: { s: SettingsView }) {
  const style = s.terminal;
  if (!style) return null;
  const change = (patch: Partial<typeof style>) => save({ terminal: { ...style, ...patch } });
  const color = (name: string, text: string) => <span style={{ color: `var(--term-${name})` }}>{text}</span>;
  return <>
    <div className="terminal-preview" data-terminal={style.theme} aria-hidden
      style={{ fontFamily: terminalFont(style.font), fontSize: style.size, lineHeight: style.lineHeight / 100 }}>
      {color("cyan", "~/versta")} on {color("magenta", "\ue0a0 main")} {color("red", "!2")} {color("green", "+18")} {color("red", "−4")} took {color("yellow", "3s")}{"\n"}
      {color("green", "❯")} ls {color("dim", "--all")}{"\n"}
      {color("blue", "docs")}  {color("blue", "web")}  go.mod  {color("green", "build.sh")}  README.md{"\n"}
      {color("green", "❯")} <i className={style.cursor} />
    </div>
    <Group foot={t.terminalFontNote()}>
      <Row title={t.terminalTheme()}>
        <Select label={t.terminalTheme()} value={style.theme} onChange={theme => change({ theme })} options={s.terminalThemes} />
      </Row>
      <Row title={t.terminalFont()}>
        <FontPicker label={t.terminalFont()} value={style.font} onChange={font => change({ font })} />
      </Row>
      <Row title={t.terminalSize()}>
        <Select label={t.terminalSize()} value={String(style.size)} options={Array.from({ length: 15 }, (_, i) =>
          ({ id: String(i + 10), name: String(i + 10) }))} onChange={size => change({size: Number(size)})} />
      </Row>
      <Row title={t.terminalLineHeight()}>
        <Segmented value={String(style.lineHeight)} onChange={height => change({ lineHeight: Number(height) })} options={[
          { id: "100", name: t.lineTight() }, { id: "115", name: t.lineNormal() }, { id: "135", name: t.lineLoose() },
        ]} />
      </Row>
    </Group>
    <Group head={t.terminalCursorGroup()}>
      <Row title={t.terminalCursor()}>
        <Select label={t.terminalCursor()} value={style.cursor} onChange={cursor => change({ cursor })} options={[
          { id: "block", name: t.cursorBlock() }, { id: "bar", name: t.cursorBar() }, { id: "underline", name: t.cursorUnderline() },
        ]} />
      </Row>
      <Row title={t.terminalBlink()}>
        <Toggle on={style.blink} label={t.terminalBlink()} onChange={blink => change({blink})} />
      </Row>
    </Group>
    <Group head={t.terminalBehavior()}>
      <Row title={t.terminalScrollback()} sub={t.terminalScrollbackNote()}>
        <Select label={t.terminalScrollback()} value={String(style.scrollback)} onChange={lines => change({ scrollback: Number(lines) })}
          options={[1000, 5000, 20000, 100000].map(n => ({ id: String(n), name: t.terminalLines(n.toLocaleString()) }))} />
      </Row>
      <Row title={t.terminalCopyOnSelect()}>
        <Toggle on={style.copyOnSelect} label={t.terminalCopyOnSelect()} onChange={copyOnSelect => change({ copyOnSelect })} />
      </Row>
      <Row title={t.terminalOptionMeta()} sub={t.terminalOptionMetaNote()}>
        <Toggle on={style.optionMeta} label={t.terminalOptionMeta()} onChange={optionMeta => change({ optionMeta })} />
      </Row>
    </Group>
  </>;
}
