import { useSyncExternalStore } from "react";
import { Button } from "@versta/ui";
import { failure } from "../../errors";
import { bi } from "../../prefs";

// A rejected bridge call can arrive after switching sessions or unmounting the dock.
// Keep only failed requests, in this window, until explicitly restored or dismissed.
type Failure = { text: string; reason: string; draft: boolean };
const failures = new Map<string, Failure[]>();
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => { listeners.delete(listener); };
}

function update(session: string, queue: Failure[]) {
  if (queue.length) failures.set(session, queue);
  else failures.delete(session);
  for (const listener of listeners) listener();
}

export function reportSendFailure(session: string, text: string, error: unknown, draft = false) {
  const reason = failure(error).message;
  const queue = failures.get(session) ?? [];
  // Limit retained drafts even if the bridge stays offline for the entire window lifetime.
  if (queue.some(f => f.draft === draft && f.text === text && f.reason === reason)) return;
  update(session, [...queue.slice(-9), { text, reason, draft }]);
}

/** useSendFailure is a send or a draft of the session still being lost. */
export function useSendFailure(session: string) {
  return useSyncExternalStore(subscribe, () => !!failures.get(session)?.length);
}

export function SendFailure({ session, draft, restore }: {
  session: string; draft: string; restore: (text: string) => void;
}) {
  const queue = useSyncExternalStore(subscribe, () => failures.get(session));
  const failed = queue?.[0];
  if (!failed) return null;
  const dismiss = () => update(session, (failures.get(session) ?? []).filter(f => f !== failed));
  const append = !!draft && draft !== failed.text;
  return <div className="send-failure" key={session}>
    <div className="notice-row">
      <strong role="alert">{failed.draft ? bi("草稿未保存，请复制文字后重新打开会话", "Draft not saved. Copy the text and reopen this session.") : bi("未确认发送，请先核对会话", "Send unconfirmed. Check the conversation first.")}</strong>
      <div className="notice-acts">
        {failed.text && <Button small className="restore" onClick={() => {
          restore(append ? draft + "\n" + failed.text : failed.text);
          dismiss();
        }}>{append ? bi("追加到草稿", "Append to draft") : bi("恢复文字", "Restore text")}</Button>}
        <Button small onClick={dismiss}>{bi("忽略", "Dismiss")}</Button>
      </div>
    </div>
    <details>
      <summary>{bi("查看详情", "Details")}{queue.length > 1 && ` (1/${queue.length})`}</summary>
      <div className="failure-detail sel">{failed.reason}{failed.text && "\n\n" + failed.text}</div>
    </details>
  </div>;
}
