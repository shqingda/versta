import { useLayoutEffect, useRef, useImperativeHandle, type ComponentProps, type Ref } from "react";
import type { Action } from "./UI";

type Layer = ComponentProps<"div"> & { motion?: boolean };

export function Popover({ motion, className = "", ...props }: Layer) {
  return <div className={`pop raised ${motion ? "m-pop" : ""} ${className}`} {...props} />;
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

/** 指针真的动了。列表在不动的指针下滚过时，WebKit 也会发移动事件。 */
export const moved = (e: { movementX: number; movementY: number }) => !!(e.movementX || e.movementY);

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
    // 菜单刚打开时一项都不选，和系统菜单一样；有搜索框就先进搜索框。
    const start = menu ? root.querySelector<HTMLElement>("input:enabled:not([type=range])") : controls()[0];
    if (!root.contains(document.activeElement)) (start ?? root).focus({ preventScroll: true });
    // 菜单里指针和按键共用一个焦点，所以最多一项是灰的。
    const point = (e: PointerEvent) => {
      const active = document.activeElement;
      if (active !== root && active !== document.body && !(root.contains(active) && active!.matches(".pi"))) return;
      const item = e.type === "pointerleave" ? root : moved(e) && (e.target as Element).closest<HTMLElement>("button.pi:enabled");
      if (item && item !== active) item.focus({ preventScroll: true });
    };
    if (menu) {
      root.addEventListener("pointermove", point);
      root.addEventListener("pointerleave", point);
    }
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
      root.removeEventListener("pointermove", point);
      root.removeEventListener("pointerleave", point);
      if (root.contains(document.activeElement)) opener.current?.focus({ preventScroll: true });
    };
  }, [hidden, menu]);
  return node;
}

export function DialogPopover({ ref, ...props }: Layer) {
  const node = useLayer(ref, props.hidden);
  return <Popover ref={node} role="dialog" tabIndex={-1} {...props} />;
}

type Point = { x: number; y: number };

/** Context menu coordinates are viewport pixels. Measure after layout to account for zoom. */
export function Menu({ ref, point, ...props }: Layer & { point?: Point }) {
  const node = useLayer(ref, props.hidden, true);
  useLayoutEffect(() => {
    const el = node.current;
    if (!el || !point || props.hidden) return;
    const place = () => {
      const root = el.closest<HTMLElement>(".win") ?? document.documentElement;
      const bounds = root.getBoundingClientRect();
      const scale = bounds.width / root.offsetWidth || 1;
      const width = Math.min(bounds.width, window.innerWidth) / scale;
      const height = Math.min(bounds.height, window.innerHeight) / scale;
      el.style.maxHeight = height + "px";
      el.style.overflowY = "auto";
      el.style.left = Math.max(0, Math.min((point.x - bounds.left) / scale, width - el.offsetWidth)) + "px";
      el.style.top = Math.max(0, Math.min((point.y - bounds.top) / scale, height - el.offsetHeight)) + "px";
    };
    place();
    const observer = new ResizeObserver(place);
    observer.observe(el);
    window.addEventListener("resize", place);
    return () => {
      observer.disconnect();
      window.removeEventListener("resize", place);
    };
  }, [point, props.hidden]);
  return <Popover ref={node} role="menu" tabIndex={-1} {...props} />;
}

export function MenuItem({ danger, className = "", ...props }: Action) {
  return <button role="menuitem" className={`pi ${danger ? "danger" : ""} ${className}`} {...props} />;
}
