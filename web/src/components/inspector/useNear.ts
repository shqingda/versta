import { type RefObject, useEffect, useState } from "react";

/** 元素是否在视野内，或即将滚动到。 */
export function useNear(el: RefObject<HTMLElement | null>) {
  const [near, setNear] = useState(false);
  useEffect(() => {
    const watch = new IntersectionObserver((all) => setNear(all.at(-1)!.isIntersecting), { root: el.current!.closest(".files"), rootMargin: "800px 0px" });
    watch.observe(el.current!);
    return () => watch.disconnect();
  }, [el]);
  return near;
}
