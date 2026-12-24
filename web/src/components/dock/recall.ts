export type Recalled = { at: number; text: string };

/**
 * 在发过的话 sent 里往前（up）或往后翻一条，没有可翻的返回 null。
 * 只在输入框为空，或内容还是翻出来的原样时才翻；多行内容里光标先在行间移动。
 */
export function recall(sent: string[], walked: Recalled | null, text: string, up: boolean, cursor: number): Recalled | null {
  const walking = !!text && walked?.text === text;
  if (text && !walking) return null;
  if (up ? text.slice(0, cursor).includes("\n") : text.slice(cursor).includes("\n")) return null;
  const at = (walking ? walked.at : sent.length) + (up ? -1 : 1);
  if (at < 0 || at > sent.length || (!walking && !up)) return null;
  return { at, text: sent[at] ?? "" };
}
