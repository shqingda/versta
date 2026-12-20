import { Search } from "lucide-react";
import { Field } from "@versta/ui";
import { bi } from "../../prefs";
import { useChangesNavigation } from "./useChangesNavigation";

function splitPath(p: string): [string, string] {
  const i = p.lastIndexOf("/");
  return i < 0 ? [p, ""] : [p.slice(i + 1), p.slice(0, i)];
}

type Navigation = Pick<ReturnType<typeof useChangesNavigation>, "filter" | "setFilter" | "filtered" | "activeId" | "jumpTo">;

export function ChangesFileList({ navigation, openMenu }: {
  navigation: Navigation;
  openMenu: (event: React.MouseEvent, path: string) => void;
}) {
  const { filter, setFilter, filtered, activeId, jumpTo } = navigation;
  return (
    <aside className="changes-list">
      <div className="cl-search">
        <Search aria-hidden />
        <Field small value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={bi("筛选文件", "Filter files")} aria-label={bi("筛选文件", "Filter files")} />
      </div>
      <div className="cl-rows">
        {filtered.map(({ file: f, index: idx }) => {
          const [name, dir] = splitPath(f.path);
          return (
            <button
              key={f.id}
              className={`cl-row ${activeId === f.id ? "on" : ""} ${f.reverted ? "reverted" : ""}`}
              onClick={() => jumpTo(f.id, idx)}
              onContextMenu={(e) => openMenu(e, f.path)}
            >
              <span className="cl-name ell">
                <span>{name}</span>
                {dir && <span className="l3">{dir}</span>}
              </span>
              {!f.binary && (
                <span className="cl-stat">
                  {f.added > 0 && <span className="add">+{f.added}</span>}
                  {f.removed > 0 && <span className="del">−{f.removed}</span>}
                </span>
              )}
            </button>
          );
        })}
      </div>
    </aside>
  );
}
