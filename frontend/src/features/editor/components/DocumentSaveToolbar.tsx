"use client";

import { useId, useState } from "react";
import type { DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import { SaveDocumentButton } from "./SaveDocumentButton";
import { SaveStatus } from "./SaveStatus";

export function DocumentSaveToolbar({ persistence }: { persistence: DocumentPersistenceControls }) {
  const [confirmDiscard, setConfirmDiscard] = useState(false);
  const descriptionId = useId();
  const busy = persistence.phase === "saving" || persistence.phase === "loading";
  const reload = async () => { setConfirmDiscard(false); await persistence.reload(true); };
  return <section aria-label="Lưu tài liệu" className="space-y-3 rounded-xl border border-slate-200 bg-white p-4">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <SaveStatus state={persistence} />
      <div className="flex items-center gap-2">
        <button type="button" disabled={busy} className="rounded-lg border border-slate-300 px-3 py-2 text-sm disabled:opacity-50"
          onClick={() => { if (persistence.dirty) setConfirmDiscard(true); else void persistence.reload(); }}>
          Tải bản mới
        </button>
        <SaveDocumentButton canSave={persistence.canSave} saving={persistence.phase === "saving"} onSave={persistence.save} />
      </div>
    </div>
    {persistence.currentRevision !== null && <p className="text-sm text-amber-900">
      Server đang ở phiên bản {persistence.currentRevision}. Sao chép nội dung cần giữ trước khi tải bản mới.
    </p>}
    {confirmDiscard && <div role="alertdialog" aria-label="Xác nhận bỏ bản nháp" aria-describedby={descriptionId}
      className="rounded-lg border border-amber-200 bg-amber-50 p-3">
      <p id={descriptionId} className="text-sm text-amber-950">Tải bản mới sẽ bỏ thay đổi chưa lưu ở trang này.</p>
      <div className="mt-3 flex gap-3">
        <button type="button" autoFocus disabled={busy} onClick={() => setConfirmDiscard(false)} className="rounded border px-3 py-2 text-sm">Giữ bản nháp</button>
        <button type="button" disabled={busy} onClick={() => { void reload(); }} className="rounded bg-amber-900 px-3 py-2 text-sm text-white">Bỏ bản nháp và tải</button>
      </div>
    </div>}
  </section>;
}
