import { Check, ListChecks, Paperclip, Target } from "lucide-react";
import { act } from "../../actions";
import { useDismiss } from "../../hooks";
import { messages as t } from "../../locales";
import { Menu, MenuItem, usePresence } from "@versta/ui";
import { Versta } from "../../mygo";
import { bi } from "../../prefs";

/**
 * 输入框 + 号的菜单：附加文件、计划模式和 Goal 模式。
 * 它和输入框并排，而不是放在里面，因为玻璃嵌在玻璃里时，内层模糊不到后面的内容。
 */
export function AddMenu({ open, plan, goal, onClose, onMention }: { open: boolean; plan: boolean; goal: boolean; onClose: () => void; onMention: (paths: string[]) => void }) {
  const pop = usePresence(open ? true : null);
  useDismiss(open, onClose);
  if (!pop.shown) return null;
  const attach = async () => {
    onClose();
    const paths = await Versta.attachFiles().catch(() => []);
    if (paths?.length) onMention(paths);
  };
  return (
    <Menu motion className="menu addmenu" ref={pop.ref} hidden={pop.hidden} onPointerDown={(e) => e.stopPropagation()}>
      <MenuItem onClick={attach}>
        <Paperclip />
        <span>
          {t.attachFiles()}
          <span className="d">{t.attachFilesNote()}</span>
        </span>
      </MenuItem>
      <MenuItem
        role="menuitemcheckbox"
        aria-checked={plan}
        onClick={() => {
          onClose();
          act(Versta.setPlan(!plan));
        }}
      >
        <ListChecks />
        <span>
          {t.planMode()}
          <span className="d">{t.planModeNote()}</span>
        </span>
        {plan && <Check className="on" />}
      </MenuItem>
      <MenuItem
        role="menuitemcheckbox"
        aria-checked={goal}
        onClick={() => {
          onClose();
          act(Versta.setAgent(goal ? "" : "goal"));
        }}
      >
        <Target />
        <span>
          {bi("Goal 模式", "Goal Mode")}
          <span className="d">{bi("持续推进直到目标验收完成", "Keep working step by step until verified")}</span>
        </span>
        {goal && <Check className="on" />}
      </MenuItem>
    </Menu>
  );
}
