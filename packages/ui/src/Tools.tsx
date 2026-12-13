import type { ComponentProps, CSSProperties } from "react";

export function ToolGroup({ className = "", ...props }: ComponentProps<"span">) {
  return <span className={`gcap lg ${className}`} {...props} />;
}

export function ToolButton({ count, className, ...props }: ComponentProps<"button"> & { count?: boolean }) {
  return <button className={count ? "tool-count" : className} {...props} />;
}

/** A single glass selection moves between equal-width toolbar tabs. */
export function GlassTabs<T extends string>({ tabs, active, onSelect }: {
  tabs: { id: T; name: string }[];
  active: T;
  onSelect: (id: T) => void;
}) {
  const index = Math.max(0, tabs.findIndex(t => t.id === active));
  return (
    <ToolGroup className="glass-tabs" role="tablist" style={{ "--tabs": tabs.length } as CSSProperties}>
      <span aria-hidden className="lens lg" style={{ width: 100 / tabs.length + "%", translate: index * 100 + "% 0" }} />
      {tabs.map((tab, i) => (
        <ToolButton key={tab.id} role="tab" aria-selected={i === index} tabIndex={i === index ? 0 : -1}
          onClick={() => onSelect(tab.id)}
          onKeyDown={e => {
            const step = e.key === "ArrowLeft" ? -1 : e.key === "ArrowRight" ? 1 : 0;
            if (!step) return;
            e.preventDefault();
            const next = (i + step + tabs.length) % tabs.length;
            e.currentTarget.parentElement?.querySelectorAll("button")[next]?.focus();
            onSelect(tabs[next]!.id);
          }}>
          {tab.name}
        </ToolButton>
      ))}
    </ToolGroup>
  );
}
