import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type RefObject,
} from "react";
import { draftWrites, type DraftConflict, type DraftWriteStatus } from "./draftWrites";
import { reportSendFailure } from "./SendFailure";
import { useView } from "../../hooks";
import { messages as t } from "../../locales";
import { Versta } from "../../mygo";

let reportedPending = 0;

function createWrites() {
  const instance = draftWrites(
    (id, text, base, writeID) => Versta.setDraft(id, text, base, writeID),
    (id, text, error) => {
      // Dedicated conflict UI handles conflicts explicitly; keep reportSendFailure
      // for retry-exhausted save failures.
      if (instance.status(id) !== "conflict") {
        reportSendFailure(id, text, error, true);
      }
    },
    { onStateChange: () => syncPendingDrafts(instance) },
  );
  return instance;
}

let writes = createWrites();

function syncPendingDrafts(instance = writes) {
  const next = instance.pendingCount();
  if (next === reportedPending) return;
  reportedPending = next;
  const call = Versta.setPendingDrafts?.(next);
  if (call && typeof call.catch === "function") {
    void call.catch(() => {});
  }
}

/** @internal Reset module-level draft queue between unit tests. */
export function resetDraftWritesForTest() {
  writes = createWrites();
  reportedPending = 0;
}

export type DraftHandle = {
  text: string;
  setText: React.Dispatch<React.SetStateAction<string>>;
  clearDraft: () => boolean;
  beginSubmit: () => { previousDraft: string; ownsDraft: () => boolean };
  commitSubmit: (targetSession: string, sent: string, previousDraft: string) => void;
  restoreSubmit: (targetSession: string, sent: string, previousDraft: string) => boolean;
  clearMatchingDraft: (targetSession: string, candidates: string[]) => void;
  draftStatus: DraftWriteStatus;
  draftConflict: DraftConflict | null;
  unsavedText: string | null;
  retryDraft: () => void;
  keepLocalDraft: () => void;
  useServerDraft: () => void;
  dismissDraftFailure: () => void;
};

function matchesAnyCandidate(value: string, candidates: string[]): boolean {
  return candidates.some((c) => c !== "" && value === c);
}

/**
 * 输入框的内容。打字时只改页面状态，停手片刻后把草稿存进 Go；
 * 换会话、重连或 Go 换了草稿（例如回到之前的提问）时，先核对服务端快照再合并或提示冲突。
 */
export function useDraft(area: RefObject<HTMLTextAreaElement | null>): DraftHandle {
  const composer = useView((s) => s.composer);
  const sessionId = useView((s) => s.current?.id) ?? "";
  const connection = useView((s) => s.app.connection);

  const [text, setText] = useState(composer?.draft ?? "");
  const loaded = useRef(""); // 输入框里是哪个会话的草稿
  const takenRev = useRef(""); // 已取过的 draftFor + draftRev
  const lastSnap = useRef(""); // 已核对过的完整服务端快照键
  const prevConn = useRef(connection);
  const queued = useRef(""); // 最后交给写入队列的内容，不代表已落盘
  const typed = useRef(text);
  typed.current = text;

  const subscribe = useCallback((listener: () => void) => writes.subscribe(listener), []);
  const draftStatus = useSyncExternalStore<DraftWriteStatus>(
    subscribe,
    () => (sessionId ? writes.status(sessionId) : "idle"),
    () => "idle",
  );
  const draftConflict = useSyncExternalStore(
    subscribe,
    () => (sessionId ? writes.conflict(sessionId) : null),
    () => null,
  );
  const unsavedText = useSyncExternalStore(
    subscribe,
    () => (sessionId ? writes.unsavedText(sessionId) : null),
    () => null,
  );

  // 不等停手，马上存：切走、隐藏窗口、重连核对或退出时，最后几个字也要留下。
  const flush = useCallback(() => {
    if (!loaded.current || typed.current === queued.current) return;
    queued.current = typed.current;
    writes.save(loaded.current, typed.current);
  }, []);

  useEffect(() => {
    syncPendingDrafts();
    // 按下 ⌘ 也算：⌘Q 退出时页面收不到别的通知。
    const key = (e: KeyboardEvent) => {
      if (e.key === "Meta") flush();
    };
    const beforeClose = (e: BeforeUnloadEvent) => {
      flush();
      syncPendingDrafts();
      if (writes.hasPending()) {
        e.preventDefault();
        e.returnValue = t.unsavedDraftCloseWarning();
      }
    };
    window.addEventListener("beforeunload", beforeClose);
    window.addEventListener("keydown", key, true);
    window.addEventListener("blur", flush);
    window.addEventListener("pagehide", flush);
    document.addEventListener("visibilitychange", flush);
    return () => {
      window.removeEventListener("beforeunload", beforeClose);
      window.removeEventListener("keydown", key, true);
      window.removeEventListener("blur", flush);
      window.removeEventListener("pagehide", flush);
      document.removeEventListener("visibilitychange", flush);
      flush();
    };
  }, [flush]);

  // Reconcile against the server snapshot BEFORE enabling online pumping so
  // reconnects verify confirmed in-flight writes or detect conflicts first.
  useLayoutEffect(() => {
    const wasOnline = prevConn.current === "ready";
    const isOnline = connection === "ready";
    prevConn.current = connection;

    if (!isOnline) {
      writes.ready(false);
    }

    if (composer) {
      const nextFor = composer.draftFor ?? "";
      const nextRevKey = `${nextFor} ${composer.draftRev ?? 0}`;
      const nextBase = composer.draftBase ?? "";
      const nextDraft = composer.draft ?? "";
      const snapKey = `${nextFor}\0${composer.draftRev ?? 0}\0${nextBase}\0${nextDraft}`;

      const sessionChanged = loaded.current !== nextFor;
      const revChanged = takenRev.current !== nextRevKey;
      const reconnected = !wasOnline && isOnline;
      const snapChanged = lastSnap.current !== snapKey;

      if (sessionChanged || revChanged || reconnected || (isOnline && snapChanged)) {
        if (sessionChanged) {
          if (loaded.current) flush();
          loaded.current = nextFor;
          takenRev.current = nextRevKey;
          lastSnap.current = snapKey;
          const next = writes.reconcile(nextFor, nextBase, nextDraft);
          queued.current = next;
          typed.current = next;
          setText(next);
          area.current?.focus();
        } else if (revChanged) {
          takenRev.current = nextRevKey;
          lastSnap.current = snapKey;
          const next = writes.reconcile(nextFor, nextBase, nextDraft);
          queued.current = next;
          typed.current = next;
          setText(next);
          area.current?.focus();
        } else {
          lastSnap.current = snapKey;
          if (nextFor) {
            // Preserve un-debounced local typing before reconciling with the
            // refreshed snapshot on same-session reconnect.
            if (loaded.current === nextFor && typed.current !== queued.current) {
              flush();
            }
            const next = writes.reconcile(nextFor, nextBase, nextDraft);
            queued.current = next;
            if (typed.current !== next) {
              typed.current = next;
              setText(next);
            }
          }
        }
      }
    }

    if (isOnline) {
      writes.ready(true);
    }
  }, [composer?.draftFor, composer?.draftRev, composer?.draftBase, composer?.draft, connection, flush]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (!sessionId || loaded.current !== sessionId) return;
    const id = setTimeout(flush, 400);
    return () => clearTimeout(id);
  }, [text, sessionId, flush]);

  // Clear the visible buffer immediately at submit start so concurrent follow-up
  // typing starts cleanly from an empty input instead of concatenating onto sent text.
  const beginSubmit = useCallback(() => {
    const previousDraft = queued.current;
    const ownsDraft = writes.capture(loaded.current);
    queued.current = "";
    typed.current = "";
    setText("");
    return { previousDraft, ownsDraft };
  }, []);

  // Finalize persisted draft cleanup once the kernel ACKs the send.
  const commitSubmit = useCallback((targetSession: string, sent: string, previousDraft: string) => {
    if (!targetSession) return;
    if (loaded.current === targetSession) {
      if (typed.current !== "") {
        // A draft acknowledgement may have echoed the pre-send buffer.
        if (typed.current !== previousDraft || typed.current !== queued.current) return;
        typed.current = "";
        setText("");
      }
      if (previousDraft !== "" || writes.unsavedText(targetSession)) {
        queued.current = "";
        writes.save(targetSession, "");
      }
      return;
    }
    writes.clearIfUnchanged(targetSession, sent);
    if (previousDraft && previousDraft !== sent) {
      writes.clearIfUnchanged(targetSession, previousDraft);
    }
  }, []);

  // Directly restore a rejected send ONLY if still on the same session and the
  // user has not typed anything new.
  const restoreSubmit = useCallback((targetSession: string, sent: string, previousDraft: string) => {
    if (!targetSession || loaded.current !== targetSession || typed.current !== "") {
      return false;
    }
    queued.current = previousDraft;
    typed.current = sent;
    setText(sent);
    return true;
  }, []);

  // Clear only a matching draft snapshot (e.g. after reconnect confirms a send
  // completed) without ever disturbing newly typed follow-up text.
  const clearMatchingDraft = useCallback((targetSession: string, candidates: string[]) => {
    if (!targetSession || !candidates.length) return;
    const unique = Array.from(new Set(candidates.filter((c) => c !== "")));
    if (!unique.length) return;
    if (loaded.current === targetSession) {
      if (typed.current === "") {
        for (const c of unique) writes.clearIfUnchanged(targetSession, c);
        return;
      }
      if (matchesAnyCandidate(typed.current, unique)) {
        queued.current = "";
        typed.current = "";
        setText("");
        writes.save(targetSession, "");
      }
      return;
    }
    for (const c of unique) writes.clearIfUnchanged(targetSession, c);
  }, []);

  const clearDraft = useCallback(() => {
    if (loaded.current !== sessionId) {
      writes.clearIfUnchanged(sessionId, text);
      return false;
    }
    if (typed.current !== text) return false;
    if (loaded.current && queued.current !== "") writes.save(loaded.current, "");
    queued.current = typed.current = "";
    setText("");
    return true;
  }, [sessionId, text]);

  const retryDraft = useCallback(() => {
    if (sessionId) writes.retry(sessionId);
  }, [sessionId]);

  const keepLocalDraft = useCallback(() => {
    if (!sessionId) return;
    flush();
    const next = writes.resolveConflictKeepLocal(sessionId);
    if (next !== undefined) {
      queued.current = next;
      typed.current = next;
      setText(next);
    }
  }, [sessionId, flush]);

  const useServerDraft = useCallback(() => {
    if (!sessionId) return;
    const next = writes.resolveConflictUseServer(sessionId);
    if (next !== undefined) {
      queued.current = next;
      typed.current = next;
      setText(next);
    }
  }, [sessionId]);

  const dismissDraftFailure = useCallback(() => {
    if (sessionId) writes.dismiss(sessionId);
  }, [sessionId]);

  const editText = useCallback<typeof setText>((next) => {
    writes.edited(loaded.current);
    setText(next);
  }, []);
  return {
    text,
    setText: editText,
    clearDraft,
    beginSubmit,
    commitSubmit,
    restoreSubmit,
    clearMatchingDraft,
    draftStatus,
    draftConflict,
    unsavedText,
    retryDraft,
    keepLocalDraft,
    useServerDraft,
    dismissDraftFailure,
  };
}
