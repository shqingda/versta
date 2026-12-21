import type { ReactNode } from "react";
import { usePresence } from "./motion";

/** 可折叠的一段。收起动画结束后卸载内容，收起着的分组不占节点。 */
export function Fold({ open, children }: { open: boolean; children: ReactNode }) {
  const content = usePresence(open ? true : null);
  return (
    <div ref={content.ref} className={`m-fold ${open ? "" : "shut"}`} inert={!open}>
      <div>{(open || content.shown) && children}</div>
    </div>
  );
}
