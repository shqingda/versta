import { usePresence } from "./motion";
import { createContext, useContext, useLayoutEffect, useRef, type ComponentProps, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { useLayer } from "./Layers";

/**
 * 弹窗。一个弹窗由三部分组成，各管一件事：
 *   Backdrop   遮罩，点它关闭
 *   useEscape  按 Esc 关闭
 *   useLayer   打开时移入焦点，Tab 在内部循环，关闭时归还焦点
 *
 * 什么时候卸载由调用方的 usePresence 决定，hidden 为 true 表示正在播放退出动画。
 * 条件渲染的弹窗也可由外层 SheetPresence 管理。
 */
type SheetProps<T extends "div" | "form"> = ComponentProps<T> & {
  wide?: boolean;
  /** 用户按 Esc 或点遮罩。 */
  onDismiss: () => void;
};

const Exit = createContext<ReturnType<typeof usePresence<boolean>> | null>(null);

/** Keep a conditional sheet mounted until its own exit finishes. */
export function SheetPresence({ children }: { children: ReactNode }) {
  const present = !!children;
  const layer = usePresence(present ? true : null);
  const last = useRef(children);
  useLayoutEffect(() => { if (present || !layer.shown) last.current = children; }, [present, children, layer.shown]);
  if (!present && !layer.shown) return null;
  return <Exit value={layer}>{present ? children : last.current}</Exit>;
}

export function Sheet({ ref, wide, className, onDismiss, ...props }: SheetProps<"div">) {
  const layer = useContext(Exit);
  const hidden = props.hidden ?? layer?.hidden;
  const node = useLayer(ref ?? layer?.ref, hidden);
  useEscape(!hidden, onDismiss);
  return (
    <Backdrop hidden={hidden} onDismiss={onDismiss}>
      <Exit value={null}>
        <div ref={node} role="dialog" aria-modal tabIndex={-1} className={sheetClass(wide, className)}
          {...props} hidden={hidden} inert={hidden === true || props.inert} />
      </Exit>
    </Backdrop>
  );
}

/** SheetForm 是本身就是表单的弹窗，回车即提交。 */
export function SheetForm({ ref, wide, className, onDismiss, ...props }: SheetProps<"form">) {
  const node = useLayer(ref, props.hidden);
  useEscape(!props.hidden, onDismiss);
  return (
    <Backdrop hidden={props.hidden} onDismiss={onDismiss}>
      <form ref={node} role="dialog" aria-modal tabIndex={-1} className={sheetClass(wide, className)} {...props} />
    </Backdrop>
  );
}

/** 遮罩和弹窗一起放到 body 下，避免打开时影响原页面的布局。 */
function Backdrop({ hidden, onDismiss, children }: { hidden?: ComponentProps<"div">["hidden"]; onDismiss: () => void; children: ReactNode }) {
  const animated = hidden !== undefined;
  return createPortal(
    <>
      <div
        className={animated ? "scrim m-scrim" : "scrim"}
        hidden={hidden}
        inert={hidden === true} onPointerDown={hidden ? undefined : onDismiss}
        // 点遮罩时浏览器会把焦点移到 body，拦住它，归还的焦点才留得住。
        onMouseDown={(e) => e.preventDefault()}
      />
      {children}
    </>,
    document.body,
  );
}

// 打开着的弹窗，后打开的在后面。Esc 只关最上面的一个。
const openSheets: (() => void)[] = [];

/**
 * 监听放在 document 上，而不是弹窗节点上：焦点意外落到 body 时，Esc 仍然有效。
 */
function useEscape(open: boolean, onDismiss: () => void) {
  const latest = useRef(onDismiss);
  latest.current = onDismiss;
  useLayoutEffect(() => {
    if (!open) return;
    const dismiss = () => latest.current();
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || openSheets.at(-1) !== dismiss) return;
      if (e.defaultPrevented) return; // 上层已处理，例如弹窗上打开的 ⌘K
      if (isComposing(e)) return;
      e.preventDefault();
      e.stopImmediatePropagation();
      dismiss();
    };
    openSheets.push(dismiss);
    document.addEventListener("keydown", onKey);
    return () => {
      openSheets.splice(openSheets.indexOf(dismiss), 1);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);
}

/**
 * 这次按键属于输入法，例如用 Esc 取消候选词。
 * WebKit 先结束组字再发按键，此时 isComposing 已是 false，只能靠 keyCode 229 识别。
 */
function isComposing(e: KeyboardEvent) {
  return e.isComposing || e.keyCode === 229;
}

function sheetClass(wide?: boolean, extra = "") {
  return `sheet raised m-sheet ${wide ? "wide" : ""} ${extra}`;
}
