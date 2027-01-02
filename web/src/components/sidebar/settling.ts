// Only moved rows block pointer activation, for the lifetime of their transition.
const moving = new Map<string, Promise<void>>();
let press: { id: string; top: number; blocked: boolean } | undefined;

export function rowTops(): Map<string, number> {
  const tops = new Map<string, number>();
  for (const el of document.querySelectorAll<HTMLElement>(".sb .ses[data-session]")) tops.set(el.dataset.session!, el.getBoundingClientRect().top);
  return tops;
}

export function rowsMoved(before: Map<string, number>, after: Map<string, number>, finished: Promise<void>) {
  for (const [id, top] of after) {
    if (Math.abs(top - (before.get(id) ?? Infinity)) > 4) moving.set(id, finished);
  }
  const release = () => {
    for (const [id, owner] of moving) if (owner === finished) moving.delete(id);
  };
  void finished.then(release, release);
}

// A press may outlast the animation. Check its target even without motion.
export function pressRow(id: string, top: number) {
  press = { id, top, blocked: moving.has(id) };
}

export function cancelRowPress() { press = undefined; }

export function canClickRow(id: string, top: number) {
  const down = press;
  press = undefined;
  return !moving.has(id) && (!down || (!down.blocked && down.id === id && Math.abs(top - down.top) <= 4));
}
