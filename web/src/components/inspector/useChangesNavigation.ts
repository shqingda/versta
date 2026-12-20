import { useCallback, useContext, useEffect, useMemo, useRef, useState } from "react";
import { PanelContent } from "../../hooks";

/** 接近列表末尾时，每次多画这么多个文件。 */
export const batch = 60;

export function useChangesNavigation() {
  const insp = useContext(PanelContent)?.inspector;
  const changes = useContext(PanelContent)?.changes;
  const [drawn, setDrawn] = useState(batch);
  const [filter, setFilter] = useState("");
  const [activeId, setActiveId] = useState("");
  const [expandTarget, setExpandTarget] = useState<{ id: string; rev: number }>({ id: "", rev: 0 });
  const filesRef = useRef<HTMLDivElement>(null);
  const files = useMemo(
    () => (changes ? changes.order.map((id) => changes.byId[id]!).filter(Boolean) : []),
    [changes],
  );
  const totals = useMemo(() => {
    let added = 0;
    let removed = 0;
    for (const f of files) {
      if (!f.binary) {
        added += f.added ?? 0;
        removed += f.removed ?? 0;
      }
    }
    return { added, removed };
  }, [files]);
  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    return files.flatMap((file, index) =>
      !q || file.path.toLowerCase().includes(q) ? [{ file, index }] : []);
  }, [files, filter]);
  const jumpTo = useCallback((id: string, idx: number) => {
    setActiveId(id);
    setExpandTarget((prev) => ({ id, rev: prev.rev + 1 }));
    if (idx >= drawn) setDrawn(idx + batch);
    requestAnimationFrame(() => {
      const el = filesRef.current?.querySelector<HTMLElement>(`[data-file-id="${CSS.escape(id)}"]`);
      el?.scrollIntoView({ behavior: "smooth", block: "start" });
    });
  }, [drawn]);
  const jumped = useRef(0);
  useEffect(() => {
    if (!insp?.jumpRev || !insp.jumpPath || insp.loading || jumped.current === insp.jumpRev) return;
    const idx = files.findIndex(f => (!insp.jumpTurn || f.turnSeq === insp.jumpTurn) &&
      (f.path === insp.jumpPath || f.abs === insp.jumpPath));
    if (idx < 0) return;
    jumped.current = insp.jumpRev;
    setFilter("");
    jumpTo(files[idx]!.id, idx);
  }, [insp, files, jumpTo]);
  return { files, totals, filtered, filter, setFilter, drawn, setDrawn, activeId, expandTarget, filesRef, jumpTo };
}
