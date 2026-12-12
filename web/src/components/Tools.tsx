import type { ComponentProps } from "react";

export function ToolGroup(props: ComponentProps<"span">) {
  return <span className="gcap lg" {...props} />;
}

export function ToolButton({ count, className, ...props }: ComponentProps<"button"> & { count?: boolean }) {
  return <button className={count ? "tool-count" : className} {...props} />;
}
