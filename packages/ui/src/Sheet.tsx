import { Dialog } from "@base-ui/react/dialog";
import { useImperativeHandle, useLayoutEffect, useRef, type ComponentProps, type ReactNode, type Ref } from "react";
import { focusOrigin } from "./Layers";

/**
 * Sheet 和 SheetForm 是应用里唯一的弹窗。焦点圈定、Esc（含输入法组字）和背景隔离
 * 交给 Base UI，外观、遮罩、动画和焦点归还由我们决定。
 *
 * 何时卸载由调用方的 usePresence 决定：hidden 为 true 表示正在退出。
 * 不传 hidden 的弹窗由 Go 状态控制，直接出现和消失，遮罩也不做淡入。
 */
type SheetProps<T extends "div" | "form"> = ComponentProps<T> & {
  wide?: boolean;
  /** 用户按 Esc 或点遮罩。 */
  onDismiss: () => void;
};

function Frame({ hidden, onDismiss, children }: { hidden?: boolean; onDismiss: () => void; children: ReactNode }) {
  return (
    // trap-focus 不锁页面滚动，窗口本身不滚动。遮罩由下面的 .scrim 处理，
    // 保留这个节点是因为快捷键和原生网页让位都靠它判断有没有弹窗。
    <Dialog.Root open={!hidden} modal="trap-focus" disablePointerDismissal onOpenChange={(open) => { if (!open) onDismiss(); }}>
      <Dialog.Portal keepMounted>
        <div className={hidden === undefined ? "scrim" : "scrim m-scrim"} hidden={hidden} onPointerDown={onDismiss}
          onMouseDown={(e) => e.preventDefault() /* 别让点击把刚归还的焦点带走 */} />
        {children}
      </Dialog.Portal>
    </Dialog.Root>
  );
}

/**
 * 焦点归还不用 Base UI 的 finalFocus。它等退出动画结束才归还，用户若在这段时间里
 * 打开了别的菜单，焦点会被抢回来。这里在关闭的瞬间归还，且只在焦点仍属于弹窗时。
 * 来源在打开时记下：等关闭时再找就晚了，打开它的菜单项可能已经卸载。
 */
function useReturnFocus<T extends HTMLElement>(ref: Ref<T> | undefined, open: boolean) {
  const node = useRef<T>(null);
  useImperativeHandle(ref, () => node.current!);
  const origin = useRef<HTMLElement | null>(null);
  const was = useRef(false);
  if (open && !was.current) origin.current = focusOrigin();
  was.current = open;
  useLayoutEffect(() => {
    if (!open) return;
    return () => {
      const active = document.activeElement;
      if (active === document.body || node.current?.contains(active)) origin.current?.focus({ preventScroll: true });
    };
  }, [open]);
  return node;
}

function sheetClass(wide?: boolean, extra = "") {
  return `sheet lg m-sheet ${wide ? "wide" : ""} ${extra}`;
}

export function Sheet({ ref, wide, className, hidden, onDismiss, ...props }: SheetProps<"div">) {
  const node = useReturnFocus(ref, !hidden);
  return (
    <Frame hidden={hidden as boolean | undefined} onDismiss={onDismiss}>
      <Dialog.Popup ref={node} finalFocus={false} aria-modal hidden={hidden} className={sheetClass(wide, className)} {...props} />
    </Frame>
  );
}

export function SheetForm({ ref, wide, className, hidden, onDismiss, ...props }: SheetProps<"form">) {
  const node = useReturnFocus(ref, !hidden);
  return (
    <Frame hidden={hidden as boolean | undefined} onDismiss={onDismiss}>
      <Dialog.Popup finalFocus={false} aria-modal hidden={hidden} className={sheetClass(wide, className)} render={<form ref={node} {...props} />} />
    </Frame>
  );
}
