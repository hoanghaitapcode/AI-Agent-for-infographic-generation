"use client";

import { useState, type ComponentType, type ReactNode, type MouseEvent } from "react";
import { createDocumentAPI, type DocumentAPI } from "../api/documents";
import { authenticatedFetch } from "../api/authenticated-fetch";
import { PlaceholderCanvas, type CanvasProps } from "../canvas/PlaceholderCanvas";
import { useDocumentPersistence, type DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import { DocumentSaveToolbar } from "./DocumentSaveToolbar";

const liveAPI = createDocumentAPI(authenticatedFetch);

export type EditorHostProps = {
  projectId: string;
  api?: DocumentAPI;
  Canvas?: ComponentType<CanvasProps>;
  demo?: boolean;
  renderTools?: (persistence: DocumentPersistenceControls, selectedId: string | null) => ReactNode;
};

// Keyed boundary prevents selection/proposal state leaking across projects.
export function EditorHost(props: EditorHostProps) {
  return <EditorSession key={props.projectId} {...props} />;
}

function EditorSession({ projectId, api = liveAPI, Canvas = PlaceholderCanvas, demo = false, renderTools }: EditorHostProps) {
  const persistence = useDocumentPersistence(projectId, api);
  const [selection, setSelection] = useState<string | null>(null);
  const [leaving, setLeaving] = useState(false);
  const [sessionMessage, setSessionMessage] = useState("");
  const selectedId = selection ?? persistence.draft?.elements.find((element) => element.kind === "text")?.id ?? null;
  const leave = (event: MouseEvent<HTMLAnchorElement>) => {
    if (persistence.readOnly && persistence.draft) { event.preventDefault(); return; }
    if (persistence.dirty) { event.preventDefault(); setLeaving(true); }
  };
  const checkSession = async () => {
    try {
      const response = await authenticatedFetch("/api/v1/auth/me", { cache: "no-store" });
      setSessionMessage(response.ok ? "Phiên đăng nhập đã sẵn sàng. Bạn có thể thử lưu lại." :
        response.status === 501 ? "Auth thật đang chờ TV1 bàn giao. Bản nháp vẫn được giữ ở trang này." : "Phiên chưa hợp lệ. Đăng nhập ở tab khác rồi kiểm tra lại.");
    } catch { setSessionMessage("Không kiểm tra được phiên. Bản nháp vẫn được giữ."); }
  };
  return <main className="mx-auto max-w-6xl space-y-6 px-6 py-8">
    <header className="flex items-center justify-between gap-4">
      <h1 className="text-2xl font-semibold">InfoCraft · Chỉnh sửa tài liệu</h1>
      <a href="/projects" onClick={leave} aria-disabled={persistence.phase === "saving" || persistence.phase === "loading"} className="rounded border px-3 py-2">Về dự án</a>
    </header>
    {demo && <p className="rounded bg-amber-50 p-3 text-amber-900">Demo TV2 — dữ liệu mẫu lưu trong trình duyệt. Chưa dùng tài khoản hoặc database thật.</p>}
    <DocumentSaveToolbar persistence={persistence} />
    {persistence.errorStatus === 401 && <section className="rounded border border-amber-300 p-4" aria-label="Khôi phục phiên">
      <p>Hãy đăng nhập lại ở tab khác để giữ bản nháp đang mở. Auth ứng dụng chờ TV1 bàn giao.</p>
      <button type="button" onClick={() => void checkSession()} className="mt-2 rounded border px-3 py-2">Kiểm tra phiên đăng nhập</button>
      {sessionMessage && <p>{sessionMessage}</p>}
    </section>}
    {leaving && <section role="alertdialog" aria-label="Rời editor" className="rounded border border-amber-300 p-4">
      <p>Rời trang sẽ bỏ thay đổi chưa lưu.</p>
      <button type="button" onClick={() => setLeaving(false)} className="m-2 rounded border px-3 py-2">Ở lại chỉnh sửa</button>
      <a href="/projects" className="m-2 rounded border px-3 py-2">Bỏ thay đổi và rời</a>
    </section>}
    {persistence.draft && <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_320px]">
      <Canvas spec={persistence.draft} readOnly={persistence.readOnly} selectedId={selectedId} onSelect={setSelection} onChange={persistence.updateDraft} />
      {renderTools?.(persistence, selectedId)}
    </div>}
  </main>;
}
