import { useMemo } from "react";
import { useView } from "../../hooks";
import { getState } from "../../store";

export function useMessageTree() {
  const structureRev = useView((s) => s.items.structureRev);
  const order = useView((s) => s.items.order);
  // 按折叠组归好子条目，顺序不变。仅在顺序、成员或父子关系变化时重建，流式增量文本不触发重建。
  const tree = useMemo(() => {
    const items = getState()?.items;
    const kids = new Map<string, string[]>();
    const top: string[] = [];
    for (const id of order ?? []) {
      const it = items?.byId[id];
      if (!it) continue;
      if (it.parent) {
        const list = kids.get(it.parent) ?? [];
        list.push(id);
        kids.set(it.parent, list);
      } else top.push(id);
    }
    return { kids, top };
  }, [order, structureRev]);
  return tree;
}
