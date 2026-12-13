import { Check, ListChecks, Paperclip } from "lucide-react";
import { act } from "../../actions";
import { useDismiss, useView } from "../../hooks";
import { messages as t } from "../../locales";
import { usePresence } from "../../motion";
import { Versta } from "../../mygo";
import { Menu, MenuItem } from "../UI";

/**
 * 输入框 + 号的菜单：附加文件和计划模式。
 * 它和输入框并排，而不是放在里面，因为玻璃嵌在玻璃里时，内层模糊不到后面的内容。
 */
export function AddMenu({ open, plan, onClose, onMention }: { open: boolean; plan: boolean; onClose: () => void; onMention: (paths: string[]) => void }) {
  const external = useView(s => s.current?.external);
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
      {!external && <MenuItem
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
      </MenuItem>}
    </Menu>
  );
}
