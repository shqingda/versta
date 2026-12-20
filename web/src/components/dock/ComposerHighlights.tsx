import { type ReactNode } from "react";
import { mentionFilePath } from "../MentionMenu";

/** 把输入框里的开头 /命令 和 @引用 拆成高亮片段，保持字宽与换行和 textarea 完全一致。 */
export function renderComposerHighlights(text: string): ReactNode {
  if (!text) return null;
  const parts: ReactNode[] = [];
  let idx = 0;
  let key = 0;

  // 开头 /command（仅在文本开头且后接空白或结尾时高亮）
  const slashMatch = /^(\/[a-zA-Z0-9_:-]+)(?=\s|$)/.exec(text);
  if (slashMatch) {
    parts.push(<span key={key++} className="tok-slash">{slashMatch[1]}</span>);
    idx = slashMatch[1]!.length;
  }

  // @mentions（在开头或空白之后的 @token）
  const re = /(^|\s)([@＠][^\s@＠]+)/g;
  re.lastIndex = idx;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text)) !== null) {
    const lead = m[1]!;
    const tok = m[2]!;
    const tokStart = m.index + lead.length;
    if (tokStart > idx) {
      parts.push(text.slice(idx, tokStart));
    }
    parts.push(<span key={key++} className="tok-mention" data-file={mentionFilePath(tok)}>{tok}</span>);
    idx = tokStart + tok.length;
  }
  if (idx < text.length) {
    parts.push(text.slice(idx));
  }
  if (text.endsWith("\n")) {
    parts.push("\u200b");
  }
  return parts;
}
