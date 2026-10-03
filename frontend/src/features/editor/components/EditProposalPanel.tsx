"use client";

import { useEffect, useRef, useState } from "react";
import { editAPI, type EditAPI, type EditProposal } from "../api/edits";
import { DocumentAPIError } from "../api/documents";
import type { DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import type { DocumentSpec } from "../types";

export function EditProposalPanel({ projectId, targetId, persistence, api = editAPI, mock = false }: {
  projectId: string; targetId: string | null; persistence: DocumentPersistenceControls; api?: EditAPI; mock?: boolean;
}) {
  const [instruction, setInstruction] = useState("");
  const [preview, setPreview] = useState<{ proposal: EditProposal; source: DocumentSpec } | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const controller = useRef<AbortController | null>(null);
  const sequence = useRef(0);
  useEffect(() => () => { ++sequence.current; controller.current?.abort(); }, []);
  const target = persistence.draft?.elements.find((element) => element.id === targetId);
  const eligible = !!target && target.kind === "text" && !target.locks.content && !persistence.dirty &&
    !persistence.readOnly && persistence.currentRevision === null;
  const applicable = eligible && !pending && preview !== null && preview.source === persistence.draft &&
    preview.proposal.targetId === targetId && preview.proposal.baseRevision === persistence.savedRevision;

  const propose = async () => {
    if (!eligible || !persistence.draft || !targetId || pending || !instruction.trim() || Array.from(instruction).length > 2000) return;
    const source = persistence.draft;
    const id = ++sequence.current;
    controller.current?.abort();
    controller.current = new AbortController();
    setPending(true); setError(null); setPreview(null);
    try {
      const proposal = await api.propose(projectId, { targetId, baseRevision: source.revision, instruction }, controller.current.signal);
      if (id !== sequence.current) return;
      const selected = source.elements.find((element) => element.id === targetId);
      if (selected?.kind !== "text" || selected.text !== proposal.diff.before) throw new Error("Đề xuất không khớp nội dung đã chọn.");
      setPreview({ proposal, source });
    } catch (cause) {
      if (id === sequence.current) setError(cause instanceof Error ? cause.message : "Không tạo được đề xuất.");
    } finally { if (id === sequence.current) setPending(false); }
  };
  const cancel = () => {
    ++sequence.current; controller.current?.abort(); setPending(false); setPreview(null); setError(null);
  };
  const apply = async () => {
    if (!applicable || !preview) return;
    const { proposal } = preview;
    const success = await persistence.applyOperation((current, signal) => {
      if (current.revision !== proposal.baseRevision) throw new DocumentAPIError(409, "revision_conflict", "Đề xuất đã cũ.", current.revision);
      return api.apply(projectId, { baseRevision: proposal.baseRevision, targetId: proposal.targetId, operations: proposal.operations }, signal);
    });
    if (success) setPreview(null);
  };
  return <aside className="space-y-4 rounded-xl border border-slate-200 bg-white p-4" aria-label="Chat sửa tiêu đề">
    <h2 className="text-lg font-semibold">Chat sửa tiêu đề</h2>
    {mock && <p className="text-sm text-amber-800">Mock, chưa dùng LLM. Nhập: Đổi tiêu đề thành: nội dung mới</p>}
    {persistence.dirty && <p>Lưu thay đổi hiện tại trước khi tạo hoặc áp dụng đề xuất.</p>}
    {!targetId && <p>Chọn một text layer để bắt đầu.</p>}
    <label className="block" htmlFor="edit-instruction">Yêu cầu chỉnh sửa</label>
    <textarea id="edit-instruction" value={instruction} disabled={pending || persistence.readOnly}
      onChange={(event) => setInstruction(event.target.value)} className="w-full rounded border border-slate-300 p-3" rows={4} />
    {Array.from(instruction).length > 2000 && <p role="alert">Yêu cầu tối đa 2000 ký tự.</p>}
    <button type="button" disabled={!eligible || pending || !instruction.trim() || Array.from(instruction).length > 2000}
      onClick={() => void propose()} className="rounded bg-emerald-800 px-4 py-2 text-white disabled:opacity-50">{pending ? "Đang tạo đề xuất…" : "Tạo đề xuất"}</button>
    {error && <p role="alert">{error}</p>}
    {preview && <section aria-label="Xem trước thay đổi" className="space-y-3">
      <p className="text-sm">Nguồn: {preview.proposal.providerSource} · revision {preview.proposal.baseRevision}</p>
      <h3>Trước</h3><p className="whitespace-pre-wrap break-words rounded bg-slate-50 p-2">{preview.proposal.diff.before}</p>
      <h3>Sau</h3><p className="whitespace-pre-wrap break-words rounded bg-emerald-50 p-2">{preview.proposal.diff.after}</p>
      {!applicable && <p>Đề xuất cần đối chiếu lại với tài liệu hiện tại. Hãy tải bản mới hoặc tạo lại đề xuất sau khi xử lý bản nháp.</p>}
      <button type="button" disabled={!applicable} onClick={() => void apply()} className="rounded bg-emerald-800 px-4 py-2 text-white disabled:opacity-50">Xác nhận áp dụng</button>
    </section>}
    {(preview || pending || error) && <button type="button" disabled={persistence.phase === "saving"} onClick={cancel} className="ml-2 rounded border px-4 py-2">Hủy đề xuất</button>}
  </aside>;
}
