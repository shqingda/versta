import type { SettingsView } from "../../mygo";
import { Row } from "@versta/ui";
import { Group } from "./common";

export function Keys({ s }: { s: SettingsView }) {
  return (
    <>
      {s.shortcuts.map((g) => (
        <Group key={g.title} head={g.title}>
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
