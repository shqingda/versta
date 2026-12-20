import { ToolButton, ToolGroup } from "@versta/ui";
import { SquarePen } from "lucide-react";
import { PanelLeft } from "../components/Icons";
import { messages as t } from "../locales";
import { Versta } from "../mygo";
import { act } from "../actions";

/**
 * WindowTools stand beside the traffic lights while the sidebar is away.
 * They belong to the window and only fade, as buttons that came and went in
 * the title bar would push the title about while the sidebar slides.
 */
export function WindowTools({ shown, onToggle }: { shown: boolean; onToggle: () => void }) {
  return (
    <ToolGroup className="win-tools" inert={!shown} aria-hidden={!shown}>
      <ToolButton title={t.showSidebar() + " ⌘B"} onClick={onToggle}>
        <PanelLeft />
      </ToolButton>
      <ToolButton title={t.newSession() + " ⌘N"} onClick={() => act(Versta.newSession(""))}>
        <SquarePen />
      </ToolButton>
    </ToolGroup>
  );
}
