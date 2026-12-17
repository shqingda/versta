import { createContext, useLayoutEffect, useMemo, type RefObject } from "react";
import { useView } from "../../hooks";
import { getState } from "../../store";

type Target = { id?: string; request?: number; ancestors: Set<string>; top?: string };

const EMPTY_TARGET: Target = { ancestors: new Set() };

/** 正在跳往的条目。折叠组据此决定要不要自动展开。 */
export const Jump = createContext<Target>(EMPTY_TARGET);

/**
 * 搜索会话内容时，Go 指定跳到哪一条。request 每次都不同，
 * 因此连续两次跳到同一条也能分清。top 是它所在的最外层条目，长会话要先把它挂载出来。
 */
export function useJump(): Target {
  const structureRev = useView((s) => s.items.structureRev);
  const id = useView((s) => s.current?.jumpId);
  const request = useView((s) => s.current?.jumpRequest);
  return useMemo(() => {
    if (!id) return EMPTY_TARGET;
    const items = getState()?.items;
    const ancestors = new Set<string>();
    let top: string | undefined = id;
    while (top && items?.byId[top]?.parent) {
      top = items.byId[top]!.parent!;
      ancestors.add(top);
    }
    return { id, request, ancestors, top };
  }, [id, request, structureRev]);
}

/** 标出跳到的那一条里的搜索词。用浏览器的高亮接口，不改动 DOM。 */
export function useMatchHighlight(scroller: RefObject<HTMLElement | null>, jump: Target, start: number, end: number) {
  const query = useView((s) => s.current?.find?.query.trim());
  useLayoutEffect(() => {
    const target = scroller.current?.querySelector("[data-jump]");
    if (!target || !query || !CSS.highlights) return;
    // Markdown 渲染后，一个词可能被拆进好几个文本节点，所以按整段文字匹配再换算回节点。
    const nodes = document.createTreeWalker(target, NodeFilter.SHOW_TEXT);
    const ranges = new Highlight();
    const expression = new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"), "giu");
    for (const match of (target.textContent ?? "").matchAll(expression)) {
      const range = new Range();
      let from = match.index, to = from + match[0].length;
      nodes.currentNode = target;
      while (nodes.nextNode()) {
        const node = nodes.currentNode;
        const length = node.textContent?.length ?? 0;
        if (from >= 0 && from < length) range.setStart(node, from);
        if (to <= length) {
          range.setEnd(node, to);
          ranges.add(range);
          break;
        }
        from -= length;
        to -= length;
      }
    }
    CSS.highlights.set("session-match", ranges);
    return () => { CSS.highlights.delete("session-match"); };
  }, [query, jump.request, jump.id, start, end]);
}
