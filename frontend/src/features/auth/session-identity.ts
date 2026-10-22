export type SessionIdentity = Readonly<{ userId: string | null; epoch: number; known: boolean }>;

const initial: SessionIdentity = { userId: null, epoch: 0, known: false };
let current = initial;
const listeners = new Set<() => void>();

function publish(next: SessionIdentity) {
  if (next.userId === current.userId && next.epoch === current.epoch && next.known === current.known) return;
  current = Object.freeze(next);
  for (const listener of listeners) listener();
}

// Identity is not a credential. The server still authorizes every request.
export const sessionIdentity = {
  getSnapshot: () => current,
  getServerSnapshot: () => initial,
  subscribe: (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener); }; },
  verify(userId: string, expectedEpoch: number) {
    if (current.epoch !== expectedEpoch) return false;
    publish({ userId, epoch: current.epoch + (current.userId !== null && current.userId !== userId ? 1 : 0), known: true });
    return true;
  },
  begin(userId: string) { publish({ userId, epoch: current.epoch + 1, known: true }); },
  end(expectedEpoch = current.epoch) {
    if (current.epoch === expectedEpoch) publish({ userId: null, epoch: current.epoch + 1, known: true });
  },
};
