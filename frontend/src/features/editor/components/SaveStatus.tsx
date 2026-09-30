import type { PersistenceState } from "../persistence";

export function SaveStatus({ state }: { state: PersistenceState }) {
  let message: string;
  if (state.phase === "idle" || state.phase === "loading") message = "Đang tải tài liệu…";
  else if (state.phase === "saving") message = "Đang lưu thay đổi…";
  else if (state.error) message = state.error;
  else if (state.dirty) message = `Chưa lưu · dựa trên phiên bản ${state.savedRevision}`;
  else message = `Đã lưu · phiên bản ${state.savedRevision}`;
  return <p role={state.error ? "alert" : "status"} aria-live="polite"
    className={`text-sm ${state.error ? "text-amber-900" : "text-slate-600"}`}>{message}</p>;
}
