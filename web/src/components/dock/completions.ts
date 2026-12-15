import { useEffect, useState, type KeyboardEvent } from "react";
import { act } from "../../actions";
import { Versta, type SlashCommand } from "../../mygo";
import { formatMentionToken, mentionQuery } from "../MentionMenu";
import { matching, slashQuery } from "../SlashMenu";

// 输入框的两个补全菜单：/ 命令和 @ 文件。焦点始终留在输入框，
// 所以按键先交给它们的 onKey，返回 true 表示已处理，输入框不再理会。

type Place = (next: string, pos: number) => void;
type Key = KeyboardEvent<HTMLTextAreaElement>;

/** 上下键在列表里循环移动，返回 0 表示不是上下键。 */
const step = (e: Key) => (e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0);

/** / 菜单：光标停在 /单词 上时出现。 */
export function useSlash({ text, cursor, setText, place, sessionId, commands }: {
  text: string;
  cursor: number;
  setText: (text: string) => void;
  place: Place;
  sessionId: string;
  commands?: SlashCommand[];
}) {
  const [sel, setSel] = useState(0);
  // 按 Esc 收起时的内容。内容没变就不再弹出，一改动又会出现。
  const [shut, setShut] = useState("");
  const token = text === shut ? null : slashQuery(text, cursor);
  const query = token?.query ?? null;
  const items = matching(commands, query);
  useEffect(() => setSel(0), [query]);

  /** 只把命令名补进输入框，等用户接着写参数。 */
  const complete = (c: SlashCommand) => {
    const start = token?.start ?? 0;
    const after = token ? text.slice(token.end) : "";
    place(text.slice(0, start) + "/" + c.name + " " + after, start + c.name.length + 2);
  };

  const pick = (c: SlashCommand) => {
    const rest = token ? (text.slice(0, token.start) + text.slice(token.end)).trim() : "";
    if (c.page) {
      // 这类命令只打开页面的一部分，不发给会话，已写的内容要留着。
      setText(rest);
      if (c.name === "changes") act(Versta.showInspector(true, "session"));
      else if (c.name === "search") act(Versta.showPalette(true));
      else if (c.name === "settings" || c.name === "skills") act(Versta.openSettings());
      else if (c.name === "model") act(Versta.showPalette(true));
      return;
    }
    if (c.args || rest) return complete(c);
    setText("");
    act(Versta.runCommand(sessionId, c.name, ""));
  };

  const onKey = (e: Key) => {
    if (!items.length) return false;
    const picked = items[sel] ?? items[0]!;
    if (step(e)) setSel((i) => (i + step(e) + items.length) % items.length);
    else if (e.key === "Enter" && !e.shiftKey) pick(picked);
    else if (e.key === "Tab") complete(picked);
    else if (e.key === "Escape") setShut(text);
    else return false;
    e.preventDefault();
    return true;
  };

  return { items, sel, pick, onKey, reopen: () => setShut("") };
}

/** @ 菜单：光标停在 @路径 上时，按输入的内容找文件。 */
export function useMentions({ text, cursor, place, sessionId, blocked }: {
  text: string;
  cursor: number;
  place: Place;
  sessionId: string;
  blocked: boolean;
}) {
  const [sel, setSel] = useState(0);
  const [shut, setShut] = useState("");
  const [files, setFiles] = useState<string[]>([]);
  const token = !blocked && text !== shut ? mentionQuery(text, cursor) : null;
  const query = token?.query ?? null;
  useEffect(() => {
    setSel(0);
    if (query === null) {
      setFiles([]);
      return;
    }
    // 继续打字会发起新的查找，晚到的旧结果不能盖掉新的。
    let alive = true;
    Versta.searchFiles(query)
      .then((found) => {
        if (alive) setFiles(found ?? []);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [query, sessionId]);

  const pick = (raw: string) => {
    if (!token) return;
    const inserted = formatMentionToken(raw);
    place(text.slice(0, token.start) + "@" + inserted + " " + text.slice(token.end), token.start + inserted.length + 2);
    setShut("");
  };

  const items = token ? files : [];
  const onKey = (e: Key) => {
    if (!items.length) return false;
    if (step(e)) setSel((i) => (i + step(e) + items.length) % items.length);
    else if ((e.key === "Enter" && !e.shiftKey) || e.key === "Tab") pick(items[sel] ?? items[0]!);
    else if (e.key === "Escape") setShut(text);
    else return false;
    e.preventDefault();
    return true;
  };

  return { items, sel, pick, onKey, dismiss: () => setShut(text), reopen: () => setShut("") };
}
