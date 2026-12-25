import { useCallback, useEffect, useRef, useSyncExternalStore } from "react";
import { reportFailure } from "../../actions";
import { answered } from "../../answering";
import { failure } from "../../errors";
import { messages as t } from "../../locales";
import { type SendResolutionView, Versta } from "../../mygo";

export type SendRecoveryKind = "uncertain" | "rejected" | "failed" | "unknown";

export type SendRecoveryItem = {
  key: string;
  sessionId: string;
  text: string;
  previousDraft?: string;
  ownsDraft?: () => boolean;
  reason: string;
  kind: SendRecoveryKind;
  commandId?: string;
  resolutionId?: string;
};

const EMPTY_RECOVERY: SendRecoveryItem[] = [];
const recoveryBySession = new Map<string, SendRecoveryItem[]>();
const listeners = new Set<() => void>();
const handledResolutions = new Set<string>();
let nextKey = 1;

function emit() {
  for (const listener of [...listeners]) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
  };
}

function setSessionRecovery(sessionId: string, items: SendRecoveryItem[]) {
  if (!sessionId) return;
  if (items.length) recoveryBySession.set(sessionId, items);
  else recoveryBySession.delete(sessionId);
  emit();
}

function addRecoveryItem(item: Omit<SendRecoveryItem, "key">) {
  const current = recoveryBySession.get(item.sessionId) ?? [];
  if (
    current.some(
      (f) =>
        f.commandId === item.commandId &&
        f.kind === item.kind &&
        f.text === item.text &&
        f.reason === item.reason &&
        f.resolutionId === item.resolutionId,
    )
  ) {
    return;
  }
  setSessionRecovery(item.sessionId, [...current.slice(-9), { ...item, key: `sr-${nextKey++}` }]);
}

function removeRecoveryItem(sessionId: string, predicate: (item: SendRecoveryItem) => boolean) {
  const current = recoveryBySession.get(sessionId);
  if (!current) return;
  const next = current.filter((item) => !predicate(item));
  if (next.length !== current.length) {
    setSessionRecovery(sessionId, next);
  }
}

function extractCommandId(message: string): string | undefined {
  const match = /\(([^()\s]+)\)\s*$/.exec(message.trim());
  return match?.[1];
}

function dismissServerResolution(id?: string) {
  if (!id) return;
  const call = Versta.dismissSendResolution?.(id);
  if (call && typeof call.catch === "function") {
    void call.catch(() => {});
  }
}

/** @internal Reset per-session send recovery state between unit tests. */
export function resetSendRecoveryForTest() {
  recoveryBySession.clear();
  handledResolutions.clear();
  nextKey = 1;
  emit();
}

export type ComposerSubmitOptions = {
  sessionId: string;
  text: string;
  sendable: boolean;
  busy: boolean;
  resolvedSend?: SendResolutionView;
  onSubmitStart: () => { previousDraft: string; ownsDraft: () => boolean };
  onSubmitCommit: (sessionId: string, sent: string, previousDraft: string) => void;
  onRestoreDirect: (sessionId: string, sent: string, previousDraft: string) => boolean;
  onClearMatchingDraft: (sessionId: string, candidates: string[]) => void;
};

export function useComposerSubmit({
  sessionId,
  text,
  sendable,
  busy,
  resolvedSend,
  onSubmitStart,
  onSubmitCommit,
  onRestoreDirect,
  onClearMatchingDraft,
}: ComposerSubmitOptions) {
  const lastSentBySession = useRef<Record<string, string>>({});
  const pending = useRef(new Set<string>());
  const callbacks = useRef({ onSubmitCommit, onRestoreDirect, onClearMatchingDraft });
  callbacks.current = { onSubmitCommit, onRestoreDirect, onClearMatchingDraft };

  const recoveryItems = useSyncExternalStore(
    subscribe,
    () => (sessionId ? (recoveryBySession.get(sessionId) ?? EMPTY_RECOVERY) : EMPTY_RECOVERY),
    () => EMPTY_RECOVERY,
  );

  // Reconcile reconnect receipt outcomes from Go so completed uncertain sends
  // clear their matching draft & warning without inviting duplicate sends, while
  // failed/unknown outcomes surface recovery and dismiss cleanly when handled.
  useEffect(() => {
    if (!sessionId || !resolvedSend) return;
    if (resolvedSend.sessionId && resolvedSend.sessionId !== sessionId) return;

    const stamp = `${sessionId}:${resolvedSend.id}:${resolvedSend.status}`;
    if (handledResolutions.has(stamp)) return;
    handledResolutions.add(stamp);
    if (handledResolutions.size > 128) {
      const oldest = handledResolutions.values().next().value;
      if (oldest !== undefined) handledResolutions.delete(oldest);
    }

    // Draft/attachment writes do not clear prompt input; just dismiss once confirmed.
    if (resolvedSend.method === "draft.set") {
      if (resolvedSend.status === "completed") {
        dismissServerResolution(resolvedSend.id);
      }
      return;
    }

    const current = recoveryBySession.get(sessionId) ?? [];
    const matched =
      current.find((item) => item.commandId && item.commandId === resolvedSend.id) ??
      current.find((item) => item.resolutionId === resolvedSend.id);

    if (resolvedSend.status === "completed") {
      const candidates = [matched?.text, matched?.previousDraft, resolvedSend.text].filter(
        (v): v is string => !!v,
      );
      if (candidates.length && matched?.ownsDraft?.()) {
        callbacks.current.onClearMatchingDraft(sessionId, candidates);
      }
      if (matched) {
        removeRecoveryItem(sessionId, (item) => item.key === matched.key);
      }
      dismissServerResolution(resolvedSend.id);
      return;
    }

    const nextKind: SendRecoveryKind =
      resolvedSend.status === "failed"
        ? "failed"
        : resolvedSend.status === "unknown"
          ? "unknown"
          : "uncertain";
    const resolvedText = matched?.text || resolvedSend.text || "";
    const resolvedReason = resolvedSend.error || matched?.reason || t.sendUnconfirmed();

    if (matched) {
      setSessionRecovery(
        sessionId,
        current.map((item) =>
          item.key === matched.key
            ? {
                ...item,
                kind: nextKind,
                text: resolvedText,
                reason: resolvedReason,
                resolutionId: resolvedSend.id,
              }
            : item,
        ),
      );
    } else {
      addRecoveryItem({
        sessionId,
        text: resolvedText,
        reason: resolvedReason,
        kind: nextKind,
        commandId: resolvedSend.id,
        resolutionId: resolvedSend.id,
      });
    }
  }, [
    sessionId,
    resolvedSend?.id,
    resolvedSend?.sessionId,
    resolvedSend?.method,
    resolvedSend?.status,
    resolvedSend?.text,
    resolvedSend?.error,
  ]);

  const send = useCallback(
    (steer = false) => {
      if (!sendable || !sessionId || pending.current.has(sessionId)) return;
      const targetSession = sessionId;
      const sent = text;
      pending.current.add(targetSession);
      if (sent.trim()) lastSentBySession.current[targetSession] = sent;

      // Capture snapshot and clear the composer cleanly BEFORE awaiting kernel ACK
      // so immediate follow-up typing starts in a fresh buffer (never concatenated).
      const { previousDraft, ownsDraft } = onSubmitStart();
      const request = steer && busy ? Versta.steer(targetSession, sent) : Versta.submit(targetSession, sent, answered());

      void request
        .then(
          () => {
            if (ownsDraft()) callbacks.current.onSubmitCommit(targetSession, sent, previousDraft);
          },
          (error) => {
            const parsed = failure(error);
            if (parsed.kind === "uncertain" || parsed.kind === "connection") {
              // Mid-flight disconnect / uncertain outcome: NEVER auto-resend,
              // keep recoverable copy, and show unconfirmed warning.
              addRecoveryItem({
                sessionId: targetSession,
                text: sent,
                previousDraft,
                ownsDraft,
                reason: parsed.message || t.sendUnconfirmed(),
                kind: "uncertain",
                commandId: extractCommandId(parsed.message),
              });
              return;
            }
            // Explicit rejection: restore directly only if the user hasn't typed
            // new text; otherwise surface an independent recoverable entry.
            if (sent !== "" && callbacks.current.onRestoreDirect(targetSession, sent, previousDraft)) {
              reportFailure(error);
              return;
            }
            addRecoveryItem({
              sessionId: targetSession,
              text: sent,
              previousDraft,
              reason: parsed.message,
              kind: "rejected",
            });
          },
        )
        .finally(() => {
          pending.current.delete(targetSession);
        });
    },
    [sendable, sessionId, text, busy, onSubmitStart],
  );

  const dismissRecovery = useCallback((item: SendRecoveryItem) => {
    removeRecoveryItem(item.sessionId, (existing) => existing.key === item.key);
    dismissServerResolution(item.resolutionId);
  }, []);

  const restoreRecovery = useCallback(
    (item: SendRecoveryItem, currentDraft: string, apply: (next: string) => void) => {
      if (item.text) {
        const next = currentDraft && currentDraft !== item.text ? `${currentDraft}\n${item.text}` : item.text;
        apply(next);
      }
      removeRecoveryItem(item.sessionId, (existing) => existing.key === item.key);
      dismissServerResolution(item.resolutionId);
    },
    [],
  );

  return { send, lastSentBySession, recoveryItems, dismissRecovery, restoreRecovery };
}
