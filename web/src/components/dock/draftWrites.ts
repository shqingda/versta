// One in-flight compare-and-set per session. Edits during a write replace only
// its successor, never the revision against which the write was made.
type Write = (id: string, text: string, base: string) => Promise<string>;
type Slot = { text: string; base: string; busy: boolean; attempts: number };
export function draftWrites(write: Write, failed: (id: string, text: string, error: unknown) => void) {
  const pending = new Map<string, Slot>();
  const bases = new Map<string, string>();
  let online = true;
  async function pump(id: string, slot: Slot) {
    if (!online || slot.busy || pending.get(id) !== slot) return;
    slot.busy = true;
    const text = slot.text;
    try {
      slot.base = await write(id, text, slot.base);
      bases.set(id, slot.base);
      slot.attempts = 0;
      slot.busy = false;
      if (text === slot.text) pending.delete(id);
      else void pump(id, slot);
    } catch (error) {
      slot.busy = false;
      const conflict = /draft_conflict/.test(String(error));
      if (!conflict && !online) return;
      if (!conflict && ++slot.attempts <= 2) {
        setTimeout(() => void pump(id, slot), slot.attempts * 500);
        return;
      }
      pending.delete(id);
      failed(id, slot.text, error);
    }
  }
  return {
    open(id: string, base: string, text: string) {
      if (!pending.has(id)) bases.set(id, base);
      return pending.get(id)?.text ?? text;
    },
    save(id: string, text: string) {
      const slot = pending.get(id) ?? { text, base: bases.get(id) ?? "", busy: false, attempts: 0 };
      slot.text = text;
      pending.set(id, slot);
      void pump(id, slot);
    },
    ready(value: boolean) {
      online = value;
      if (online) pending.forEach((slot, id) => void pump(id, slot));
    },
  };
}
