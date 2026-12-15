import type { User } from "./types";

export type SessionIdentity = Readonly<{
  userId: string | null;
  user: User | null;
  epoch: number;
  known: boolean;
  checkFailed: boolean;
}>;

const initial: SessionIdentity = { userId: null, user: null, epoch: 0, known: false, checkFailed: false };
let current = initial;
const listeners = new Set<() => void>();

function publish(next: SessionIdentity) {
  if (next.userId === current.userId && next.epoch === current.epoch && next.known === current.known &&
      next.checkFailed === current.checkFailed && next.user?.email === current.user?.email &&
      next.user?.displayName === current.user?.displayName) return;
  current = Object.freeze(next);
  for (const listener of listeners) listener();
}

// Identity is not a credential. The server still authorizes every request.
export const sessionIdentity = {
  getSnapshot: () => current,
  getServerSnapshot: () => initial,
  subscribe: (listener: () => void) => { listeners.add(listener); return () => { listeners.delete(listener); }; },
  verify(userId: string, expectedEpoch: number, user: User | null = null) {
    if (current.epoch !== expectedEpoch) return false;
    const sameUser = current.userId === userId;
    publish({
      userId,
      user: user ?? (sameUser ? current.user : null),
      epoch: current.epoch + (current.userId !== null && !sameUser ? 1 : 0),
      known: true,
      checkFailed: false,
    });
    return true;
  },
  begin(userId: string, user: User | null = null) {
    publish({ ...initial, userId, user, epoch: current.epoch + 1, known: true });
  },
  invalidate() { publish({ ...initial, epoch: current.epoch + 1 }); },
  markChecking(epoch: number) {
    if (current.epoch === epoch && current.checkFailed) publish({ ...current, checkFailed: false });
  },
  markCheckFailed(epoch: number) {
    if (current.epoch === epoch && !current.known) publish({ ...current, checkFailed: true });
  },
  end(expectedEpoch = current.epoch) {
    if (current.epoch !== expectedEpoch) return false;
    publish({ ...initial, epoch: current.epoch + 1, known: true });
    return true;
  },
};
