import { useLayoutEffect, useRef, useImperativeHandle, type ComponentProps, type Ref } from "react";
import type { Action } from "./UI";

type Layer = ComponentProps<"div"> & { motion?: boolean };

export function Popover({ motion, className = "", ...props }: Layer) {
  return <div className={`pop lg ${motion ? "m-pop" : ""} ${className}`} {...props} />;
}

// 每个打开的浮层从哪里来。菜单项打开弹窗时，菜单随即关闭，焦点应回到菜单的触发处。
const origins = new WeakMap<Element, Element | null>();

/** 当前焦点的来源。焦点在浮层里时取打开该浮层的元素，落在 body 上时没有来源。 */
export function focusOrigin(): HTMLElement | null {
  const active = document.activeElement;
  const layer = active?.closest("[data-layer]");
  const el = layer ? origins.get(layer) : active;
  return el instanceof HTMLElement && el !== document.body ? el : null;
}

// 退出动画依赖真实节点。焦点管理和 usePresence 共用同一个 ref。
export function useLayer<T extends HTMLElement>(ref: Ref<T> | undefined, hidden: boolean | string | undefined, menu = false) {
  const node = useRef<T>(null);
  useImperativeHandle(ref, () => node.current!);
  const opener = useRef(document.activeElement);
  useLayoutEffect(() => {
    const root = node.current;
    if (!root || hidden) return;
    root.dataset.layer = "";
    origins.set(root, opener.current);
    const controls = () => Array.from(root.querySelectorAll<HTMLElement>(
      'button:enabled,input:enabled,select:enabled,textarea:enabled,[tabindex="0"]'
    )).filter(x => x.tabIndex >= 0 && x.getClientRects().length);
    if (!root.contains(document.activeElement)) (controls()[0] ?? root).focus({ preventScroll: true });
    const keys = (e: KeyboardEvent) => {
      const items = controls();
      if (!items.length) return;
      const i = items.indexOf(document.activeElement as HTMLElement);
      let next: number;
      if (menu && e.key === "ArrowDown") next = i + 1;
      else if (menu && e.key === "ArrowUp") next = i - 1;
      else if (menu && e.key === "Home") next = 0;
      else if (menu && e.key === "End") next = items.length - 1;
      else if (e.key === "Tab") next = i + (e.shiftKey ? -1 : 1);
      else return;
      e.preventDefault();
      e.stopPropagation();
      items[(next + items.length) % items.length]?.focus();
    };
    root.addEventListener("keydown", keys);
    return () => {
      root.removeEventListener("keydown", keys);
      if (opener.current instanceof HTMLElement && root.contains(document.activeElement)) opener.current.focus({ preventScroll: true });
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
