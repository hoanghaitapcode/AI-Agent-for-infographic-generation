import { createTimedRequest } from "@/lib/api/request";
import { getMe } from "./api";
import { sessionIdentity } from "./session-identity";

let pending: { epoch: number; cancel: () => void; promise: Promise<void> } | undefined;

export function refreshSession(): Promise<void> {
  const { epoch } = sessionIdentity.getSnapshot();
  if (pending?.epoch === epoch) return pending.promise;
  pending?.cancel();
  sessionIdentity.markChecking(epoch);

  const request = createTimedRequest();
  const promise = getMe(request.signal).then(() => {}, () => {
    sessionIdentity.markCheckFailed(epoch);
  }).finally(() => {
    request.finish();
    if (pending?.promise === promise) pending = undefined;
  });
  pending = { epoch, cancel: () => request.cancel("session_changed"), promise };
  return promise;
}
