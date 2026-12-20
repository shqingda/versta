import { IconButton, Menu, MenuItem, usePresence } from "@versta/ui";
import { useState } from "react";
import { Check, Plus, ChevronsUpDown } from "lucide-react";
import { messages as t } from "../../locales";
import { bi } from "../../prefs";
import { Versta } from "../../mygo";
import { useView, useDismiss } from "../../hooks";
import { act } from "../../actions";

export function ProjectFilter() {
  const app = useView((s) => s.app);
  const projects = useView((s) => s.projects);
  const [open, setOpen] = useState(false);
  const menu = usePresence(open ? true : null);
  const current = projects?.byId[app?.filter || ""];
  const pick = (cwd: string) => {
    setOpen(false);
    act(Versta.filterProject(cwd));
  };
  useDismiss(open, () => setOpen(false));
  return (
    <div className="pfilter">
      <button className={`popup ${open ? "open" : ""}`} onPointerDown={(e) => e.stopPropagation()} onClick={() => setOpen(!open)} aria-expanded={open}>
        <span className="ell">{current?.name ?? bi("项目", "Projects")}</span>
        <ChevronsUpDown className="ud" />
      </button>
      <IconButton className="pfilter-add" title={t.chooseFolder()} onClick={() => act(Versta.chooseFolder())}>
        <Plus size={15} />
      </IconButton>
      {menu.shown && (
        <Menu motion className="menu" ref={menu.ref} hidden={menu.hidden} onPointerDown={(e) => e.stopPropagation()}>
          <MenuItem onClick={() => pick("")}>
            <span className="ck">{!app?.filter && <Check />}</span>
            {t.allProjects()}
          </MenuItem>
          <hr />
          {projects?.order.map((cwd) => {
            const p = projects.byId[cwd]!;
            return (
              <MenuItem key={cwd} onClick={() => pick(cwd)} title={cwd}>
                <span className="ck">{p.selected && <Check />}</span>
                <span className="ell">{p.name}</span>
                <span className="n">{p.sessions}</span>
              </MenuItem>
            );
          })}
          <hr />
          <MenuItem

            onClick={() => {
              setOpen(false);
              act(Versta.showArchived(!app?.showArchived));
            }}
          >
            <span className="ck">{app?.showArchived && <Check />}</span>
            {t.showArchived()}
          </MenuItem>
          <MenuItem

            onClick={() => {
              setOpen(false);
              act(Versta.chooseFolder());
            }}
          >
            <span className="ck" />
            {t.addProject()}
          </MenuItem>
        </Menu>
      )}
    </div>
  );
}
