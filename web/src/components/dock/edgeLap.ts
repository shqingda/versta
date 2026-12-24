import { type RefObject, useLayoutEffect } from "react";

type Frame = { offset: number; transform: string };

/**
 * 沿 w×h、圆角 r 的边走一圈的关键帧，从左上角圆角之后开始顺时针，速度均匀。
 * 用位移而不用 offset-path：WebKit 每一帧都会重算后者整条路径的长度，
 * 任务运行时光这一项就占百分之几的 CPU。
 */
export function lapFrames(w: number, h: number, r: number): Frame[] {
  r = Math.min(r, w / 2, h / 2);
  const arc = r * Math.PI / 2, total = 2 * (w + h - 4 * r) + 4 * arc;
  if (!(total > 0)) return [];
  const frames: Frame[] = [];
  let gone = 0;
  const at = (x: number, y: number, turn: number) => frames.push({ offset: Math.min(1, gone / total), transform: `translate(${x.toFixed(2)}px, ${y.toFixed(2)}px) rotate(${turn.toFixed(2)}deg)` });
  const steps = 8;
  // 每条直边的终点，和接着的圆角的圆心。
  const sides = [[w - r, 0, w - r, r, w - 2 * r], [w, h - r, w - r, h - r, h - 2 * r], [r, h, r, h - r, w - 2 * r], [0, r, r, r, h - 2 * r]] as const;
  at(r, 0, 0);
  sides.forEach(([x, y, cx, cy, length], side) => {
    gone += length;
    at(x, y, side * 90);
    for (let i = 1; i <= steps && r > 0; i++) {
      gone += arc / steps;
      const turn = side * 90 + i * 90 / steps, a = (turn - 90) * Math.PI / 180;
      at(cx + r * Math.cos(a), cy + r * Math.sin(a), turn);
    }
  });
  frames.at(-1)!.offset = 1;
  return frames;
}

/** 任务运行时让光绕输入框的边一圈圈走，结束时（done）再走一圈。 */
export function useEdgeLap(edge: RefObject<HTMLElement | null>, running: boolean, done: boolean) {
  useLayoutEffect(() => {
    const ring = edge.current, light = ring?.firstElementChild;
    if (!ring || !light || (!running && !done)) return;
    let lap: Animation | undefined;
    const go = () => {
      const { offsetWidth: w, offsetHeight: h } = ring;
      const now = lap?.currentTime ?? 0;
      lap?.cancel();
      // 减少动态效果时样式表让整圈一直亮着。
      if (!w || getComputedStyle(light).getPropertyValue("--still").trim()) return;
      lap = light.animate(lapFrames(w, h, parseFloat(getComputedStyle(ring).borderTopLeftRadius) || 0),
        running ? { duration: 3200, iterations: Infinity } : { duration: 1600, easing: "ease-in-out", fill: "both" });
      lap.currentTime = now;
    };
    const watch = new ResizeObserver(go);
    watch.observe(ring);
    return () => { watch.disconnect(); lap?.cancel(); };
  }, [edge, running, done]);
}
