import { useLayoutEffect, useRef, useImperativeHandle, type ComponentProps, type Ref } from "react";
import type { Action } from "./UI";

type Layer = ComponentProps<"div"> & { motion?: boolean };

export function Popover({ motion, className = "", ...props }: Layer) {
  return <div className={`pop lg ${motion ? "m-pop" : ""} ${className}`} {...props} />;
}

// 每个打开的菜单是从哪里打开的。
const menuOpeners = new WeakMap<Element, HTMLElement | null>();

/**
 * 浮层关闭后，焦点该回到哪里。一般是打开它之前的焦点。
 * 从菜单项打开弹窗是例外：选完菜单就关了，所以要回到打开菜单的按钮。
 */
function focusOrigin(): HTMLElement | null {
  const active = document.activeElement;
  const menu = active?.closest("[role=menu]");
  const el = menu ? menuOpeners.get(menu) : active;
  return el instanceof HTMLElement && el !== document.body ? el : null;
}

/**
 * 按键后焦点移到第几项，到头就绕回另一端；不归这里管的键返回 undefined。
 * i 为 -1 表示焦点在容器本身：往前走到最后一项，往后走到第一项。
 */
export function nextItem(e: { key: string; shiftKey: boolean }, i: number, count: number, menu: boolean): number | undefined {
  const before = i <= 0 ? count - 1 : i - 1;
  const after = (i + 1) % count;
  if (e.key === "Tab") return e.shiftKey ? before : after;
  if (!menu) return undefined;
  switch (e.key) {
    case "ArrowUp": return before;
    case "ArrowDown": return after;
    case "Home": return 0;
    case "End": return count - 1;
  }
}

// 退出动画依赖真实节点。焦点管理和 usePresence 共用同一个 ref。
export function useLayer<T extends HTMLElement>(ref: Ref<T> | undefined, hidden: boolean | string | undefined, menu = false) {
  const node = useRef<T>(null);
  useImperativeHandle(ref, () => node.current!);
  const opener = useRef(focusOrigin());
  useLayoutEffect(() => {
    const root = node.current;
    if (!root || hidden) return;
    if (menu) menuOpeners.set(root, opener.current);
    const controls = () => Array.from(root.querySelectorAll<HTMLElement>(
      'button:enabled,input:enabled,select:enabled,textarea:enabled,[tabindex="0"]'
    )).filter(x => x.tabIndex >= 0 && x.getClientRects().length);
    if (!root.contains(document.activeElement)) (controls()[0] ?? root).focus({ preventScroll: true });
    const keys = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.isComposing || e.keyCode === 229) return;
      if ((e.key === "Home" || e.key === "End") && e.target instanceof HTMLInputElement) return;
      const items = controls();
      if (!items.length) return;
      const i = items.indexOf(document.activeElement as HTMLElement);
      const next = nextItem(e, i, items.length, menu);
      if (next === undefined) return;
      e.preventDefault();
      e.stopPropagation();
      items[next]?.focus();
    };
    root.addEventListener("keydown", keys);
    return () => {
      root.removeEventListener("keydown", keys);
      if (root.contains(document.activeElement)) opener.current?.focus({ preventScroll: true });
    };
  }, [hidden, menu]);
  return node;
}

export function Menu({ ref, ...props }: Layer) {
  const node = useLayer(ref, props.hidden, true);
  return <Popover ref={node} role="menu" tabIndex={-1} {...props} />;
}

export function MenuItem({ danger, className = "", ...props }: Action) {
  return <button role="menuitem" className={`pi ${danger ? "danger" : ""} ${className}`} {...props} />;
}
