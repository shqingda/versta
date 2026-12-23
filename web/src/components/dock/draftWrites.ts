// One in-flight compare-and-set per session. Confirmed base, in-flight snapshot,
// and latest user intent are tracked separately so retries keep the same writeID
// while successor edits/clears allocate a new writeID.

export type DraftWrite = (id: string, text: string, base: string, writeID: string) => Promise<string>;
export type DraftWriteStatus = "idle" | "pending" | "retrying" | "conflict" | "failed";
export type DraftConflict = { localText: string; serverText: string; serverBase: string };
export type DraftWritesOptions = {
  onStateChange?: () => void;
  makeWriteID?: () => string;
};

type Flight = { text: string; base: string; writeID: string };
type ServerSnapshot = { base: string; text: string };
type Slot = {
  text: string;
  base: string;
  busy: boolean;
  attempts: number;
  attempt: number;
  paused: boolean;
  state: "active" | "conflict" | "failed";
  flight?: Flight;
  conflict?: DraftConflict;
  error?: unknown;
  timer?: ReturnType<typeof setTimeout>;
};

const maxRetries = 2; // 1 initial attempt + 2 retries = 3 total attempts

function isConflictError(error: unknown): boolean {
  const msg = error instanceof Error ? error.message : String(error);
  return /draft_conflict/i.test(msg);
}

function isDisconnectError(error: unknown): boolean {
  const msg = error instanceof Error ? error.message : String(error);
  return /\bnot connected\b|disconnect|connection|offline|network|bridge|uncertain|未连接|连接中断|断线|结果未知/i.test(msg);
}

// A server snapshot proves our in-flight write landed on disk only when its
// revision token matches our unique writeID AND its text matches what we wrote.
// Never blind-match by raw content hash alone when ownership is unprovable.
function flightConfirmed(flight: Flight, serverBase: string, serverText: string): boolean {
  if (!flight.writeID || !serverBase) return false;
  const sep = serverBase.lastIndexOf(":");
  if (sep <= 0) return false;
  return serverBase.slice(sep + 1) === flight.writeID && serverText === flight.text;
}

export function draftWrites(
  write: DraftWrite,
  failed: (id: string, text: string, error: unknown) => void,
  options?: DraftWritesOptions,
) {
  const slots = new Map<string, Slot>();
  const bases = new Map<string, string>();
  const generations = new Map<string, number>();
  const latest = new Map<string, string>();
  const serverSnapshots = new Map<string, ServerSnapshot>();
  const listeners = new Set<() => void>();
  const makeWriteID = options?.makeWriteID ?? (() => crypto.randomUUID());
  let online = true;

  function notify() {
    options?.onStateChange?.();
    for (const listener of [...listeners]) listener();
  }

  function clearTimer(slot: Slot) {
    if (slot.timer !== undefined) {
      clearTimeout(slot.timer);
      slot.timer = undefined;
    }
  }

  function enterConflict(id: string, slot: Slot, serverBase: string, serverText: string, error: unknown) {
    clearTimer(slot);
    slot.attempt++;
    slot.busy = false;
    slot.paused = false;
    const wasConflict = slot.state === "conflict";
    slot.state = "conflict";
    slot.error = error;
    slot.conflict = { localText: slot.text, serverText, serverBase };
    notify();
    if (!wasConflict) failed(id, slot.text, error);
  }

  async function pump(id: string, slot: Slot) {
    if (
      !online ||
      slot.busy ||
      slot.paused ||
      slot.timer !== undefined ||
      slot.state !== "active" ||
      slots.get(id) !== slot
    ) {
      return;
    }
    slot.busy = true;
    // An interrupted/failed in-flight operation retries with the same writeID;
    // a new edit/clear after confirmation allocates a fresh writeID.
    const flight = (slot.flight ??= { text: slot.text, base: slot.base, writeID: makeWriteID() });
    const attempt = ++slot.attempt;
    notify();
    try {
      const nextBase = await write(id, flight.text, flight.base, flight.writeID);
      if (slots.get(id) !== slot || slot.attempt !== attempt || slot.flight !== flight) return;
      slot.busy = false;
      slot.base = nextBase;
      slot.flight = undefined;
      slot.attempts = 0;
      slot.paused = false;
      slot.error = undefined;
      bases.set(id, nextBase);
      serverSnapshots.set(id, { base: nextBase, text: flight.text });
      if (flight.text === slot.text) {
        slots.delete(id);
        notify();
      } else {
        notify();
        void pump(id, slot);
      }
    } catch (error) {
      if (slots.get(id) !== slot || slot.attempt !== attempt || slot.flight !== flight) return;
      slot.busy = false;
      if (isConflictError(error)) {
        // A rejection carries no current snapshot. Do not offer the old cache as a resolution.
        enterConflict(id, slot, "", "", error);
        return;
      }
      if (!online || isDisconnectError(error)) {
        // Pause cleanly without burning retry attempts or dropping flight/text.
        slot.paused = true;
        notify();
        return;
      }
      if (++slot.attempts <= maxRetries) {
        notify();
        slot.timer = setTimeout(() => {
          slot.timer = undefined;
          void pump(id, slot);
        }, slot.attempts * 500);
        return;
      }
      slot.state = "failed";
      slot.error = error;
      notify();
      failed(id, slot.text, error);
    }
  }

  function reconcile(id: string, serverBase: string, serverText: string): string {
    if (!id) return serverText;
    serverSnapshots.set(id, { base: serverBase, text: serverText });
    const slot = slots.get(id);
    if (!slot) {
      bases.set(id, serverBase);
      latest.set(id, serverText);
      return serverText;
    }
    if (slot.state === "conflict") {
      if (serverBase !== slot.base) slot.conflict = { localText: slot.text, serverText, serverBase };
      notify();
      return slot.text;
    }
    if (slot.flight && flightConfirmed(slot.flight, serverBase, serverText)) {
      clearTimer(slot);
      slot.attempt++;
      slot.busy = false;
      slot.base = serverBase;
      slot.flight = undefined;
      slot.attempts = 0;
      slot.paused = false;
      slot.error = undefined;
      slot.state = "active";
      bases.set(id, serverBase);
      if (slot.text === serverText) {
        slots.delete(id);
        notify();
      } else {
        notify();
        void pump(id, slot);
      }
      return slot.text;
    }
    if (serverBase === slot.base) {
      return slot.text;
    }
    enterConflict(id, slot, serverBase, serverText, new Error("draft_conflict"));
    return slot.text;
  }

  return {
    // A send may clear only the revision it observed or its own outstanding
    // write. A later edit, even one with identical bytes, owns a new intent.
    capture(id: string) {
      const base = bases.get(id);
      // The captured slot advances its base only for confirmed writes,
      // including a queued successor already present at dispatch.
      const captured = slots.get(id);
      const generation = generations.get(id);
      return () => {
        if (generations.get(id) !== generation || slots.get(id)?.state === "conflict") return false;
        const snapshot = serverSnapshots.get(id);
        return !!snapshot && snapshot.base === (captured?.base ?? base);
      };
    },
    edited(id: string) {
      generations.set(id, (generations.get(id) ?? 0) + 1);
    },
    hasPending: () => slots.size > 0,
    pendingCount: () => slots.size,
    status(id: string): DraftWriteStatus {
      const slot = slots.get(id);
      if (!slot) return "idle";
      if (slot.state === "conflict") return "conflict";
      if (slot.state === "failed") return "failed";
      if (slot.attempts > 0) return "retrying";
      return "pending";
    },
    conflict(id: string): DraftConflict | null {
      const slot = slots.get(id);
      return slot?.state === "conflict" ? (slot.conflict ?? null) : null;
    },
    unsavedText(id: string): string | null {
      const slot = slots.get(id);
      return slot ? slot.text : null;
    },
    open(id: string, base: string, text: string): string {
      return reconcile(id, base, text);
    },
    reconcile,
    clearIfUnchanged(id: string, text: string) {
      if (!id) return;
      if (latest.get(id) === text) {
        if (text === "" && !slots.has(id)) return;
        this.save(id, "");
      }
    },
    save(id: string, text: string) {
      if (!id) return;
      generations.set(id, (generations.get(id) ?? 0) + 1);
      latest.set(id, text);
      const existing = slots.get(id);
      if (existing) {
        existing.text = text;
        if (existing.state === "conflict") {
          if (existing.conflict) {
            existing.conflict = { ...existing.conflict, localText: text };
          }
          notify();
          return;
        }
        if (existing.state === "failed") {
          existing.state = "active";
          existing.attempts = 0;
          existing.paused = false;
          existing.error = undefined;
        }
        notify();
        void pump(id, existing);
        return;
      }
      const slot: Slot = {
        text,
        base: bases.get(id) ?? "",
        busy: false,
        attempts: 0,
        attempt: 0,
        paused: false,
        state: "active",
      };
      slots.set(id, slot);
      notify();
      void pump(id, slot);
    },
    ready(value: boolean) {
      online = value;
      if (!online) {
        for (const slot of slots.values()) clearTimer(slot);
        return;
      }
      let changed = false;
      for (const [id, slot] of slots) {
        if (slot.state !== "active") continue;
        clearTimer(slot);
        if (slot.attempts !== 0 || slot.paused) {
          slot.attempts = 0;
          slot.paused = false;
          changed = true;
        }
        void pump(id, slot);
      }
      if (changed) notify();
    },
    retry(id: string): boolean {
      const slot = slots.get(id);
      if (!slot || slot.state === "conflict") return false;
      clearTimer(slot);
      slot.state = "active";
      slot.attempts = 0;
      slot.paused = false;
      slot.error = undefined;
      notify();
      void pump(id, slot);
      return true;
    },
    dismiss(id: string): boolean {
      const slot = slots.get(id);
      if (!slot || slot.state !== "failed") return false;
      clearTimer(slot);
      slot.attempt++;
      slots.delete(id);
      const snap = serverSnapshots.get(id);
      if (snap) latest.set(id, snap.text);
      else latest.delete(id);
      notify();
      return true;
    },
    resolveConflictKeepLocal(id: string, base?: string): string | undefined {
      const slot = slots.get(id);
      if (!slot || slot.state !== "conflict" || !slot.conflict?.serverBase) return undefined;
      clearTimer(slot);
      slot.attempt++;
      slot.busy = false;
      slot.base = base ?? slot.conflict.serverBase;
      bases.set(id, slot.base);
      slot.flight = undefined;
      slot.conflict = undefined;
      slot.error = undefined;
      slot.attempts = 0;
      slot.paused = false;
      slot.state = "active";
      latest.set(id, slot.text);
      notify();
      void pump(id, slot);
      return slot.text;
    },
    resolveConflictUseServer(id: string): string | undefined {
      const slot = slots.get(id);
      if (!slot || slot.state !== "conflict" || !slot.conflict?.serverBase) return undefined;
      clearTimer(slot);
      slot.attempt++;
      const { serverBase, serverText } = slot.conflict;
      slots.delete(id);
      bases.set(id, serverBase);
      latest.set(id, serverText);
      serverSnapshots.set(id, { base: serverBase, text: serverText });
      notify();
      return serverText;
    },
    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
}
