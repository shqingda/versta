import type { AgentOption } from "../../mygo";

export type Excerpt = { source: string; text: string };

// Read before the menu takes focus. A range spanning multiple messages,
// an attachment, a tool or the composer has no single eligible ancestor.
export function messageExcerpt(source: string, selection: Selection | null): Excerpt | undefined {
  if (!source || !selection || selection.isCollapsed || selection.rangeCount !== 1) return;
  const ancestor = selection.getRangeAt(0).commonAncestorContainer;
  const el = ancestor.nodeType === 1 ? ancestor as Element : ancestor.parentElement;
  if (!el?.closest('.scroll[role="region"] [data-message-text]')) return;
  const text = selection.toString();
  if (text.trim()) return { source, text };
}

export function draftTargets(agents: AgentOption[], engine: string, session: string, excerpt?: Excerpt) {
  return excerpt && session === excerpt.source ? agents.filter(a => a.id !== engine && !a.signIn) : [];
}
