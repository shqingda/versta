import { messages as t } from "../../locales";
import type { SettingsView } from "../../mygo";
import { Row } from "../Controls";
import { Group } from "./common";

export function Keys({ s }: { s: SettingsView }) {
  return (
    <>
      {s.shortcuts.map((g, i) => (
        <Group key={g.title} head={g.title} foot={i === s.shortcuts.length - 1 ? t.shortcutsFoot() : undefined}>
          {g.items.map((k) => (
            <Row key={k.name} title={k.name}>
              <kbd>{k.keys}</kbd>
            </Row>
          ))}
        </Group>
      ))}
    </>
  );
}
