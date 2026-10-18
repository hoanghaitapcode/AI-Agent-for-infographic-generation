"use client";

import { useTranslations } from "next-intl";

import { useEffect, useRef, useState } from "react";
import { editAPI, type EditAPI, type EditProposal } from "../api/edits";
import { DocumentAPIError } from "../api/documents";
import type { DocumentPersistenceControls } from "../hooks/useDocumentPersistence";
import type { DocumentSpec } from "../types";
import { useToast } from "@/components/ui/toast";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";

export function EditProposalPanel({ projectId, targetId, persistence, api = editAPI, mock = false }: {
  projectId: string; targetId: string | null; persistence: DocumentPersistenceControls; api?: EditAPI; mock?: boolean;
}) {
  const t = useTranslations();
  const notify = useToast();
  const [instruction, setInstruction] = useState("");
  const [preview, setPreview] = useState<{ proposal: EditProposal; source: DocumentSpec } | null>(null);
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const sequence = useRef(0);
  useEffect(() => () => { ++sequence.current; }, []);
  const target = persistence.draft?.elements.find((element) => element.id === targetId);
  const eligible = !!target && target.kind === "text" && !target.locks.content && !persistence.dirty &&
    !persistence.readOnly && persistence.currentRevision === null;
  const applicable = eligible && !pending && preview !== null && preview.source === persistence.draft &&
    preview.proposal.targetId === targetId && preview.proposal.baseRevision === persistence.savedRevision;

  const propose = async () => {
    if (!eligible || !persistence.draft || !targetId || pending || !instruction.trim() || Array.from(instruction).length > 2000) return;
    const source = persistence.draft;
    const id = ++sequence.current;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    setPending(true); setFailed(false); setPreview(null);
    try {
      const proposal = await api.propose(projectId, { targetId, baseRevision: source.revision, instruction }, controller.signal);
      if (id !== sequence.current) return;
      controller.signal.throwIfAborted();
      const selected = source.elements.find((element) => element.id === targetId);
      if (selected?.kind !== "text" || selected.text !== proposal.diff.before) throw new Error("Đề xuất không khớp nội dung đã chọn.");
      setPreview({ proposal, source });
      notify({ id: `proposal:${projectId}`, kind: "success", message: "notifications.proposalReady" });
    } catch (cause) {
      if (id === sequence.current) {
        setFailed(true);
        const message = cause instanceof DocumentAPIError && cause.code === "clarification_required"
          ? "notifications.proposalClarification"
          : (controller.signal.aborted && controller.signal.reason === "timeout") || (cause instanceof DocumentAPIError && cause.code === "provider_timeout")
            ? "notifications.proposalTimeout"
            : cause instanceof DocumentAPIError && cause.status === 401
              ? "notifications.documentSessionExpired" : "notifications.proposalFailed";
        notify({ id: `proposal:${projectId}`, kind: "error", message });
      }
    } finally { clearTimeout(timer); if (id === sequence.current) setPending(false); }
  };
  const cancel = () => {
    ++sequence.current; setPending(false); setPreview(null); setFailed(false);
  };
  const apply = async () => {
    if (!applicable || !preview) return;
    const id = sequence.current;
    const { proposal } = preview;
    const success = await persistence.applyOperation((current, signal) => {
      if (current.revision !== proposal.baseRevision) throw new DocumentAPIError(409, "revision_conflict", "Đề xuất đã cũ.", current.revision);
      return api.apply(projectId, { baseRevision: proposal.baseRevision, targetId: proposal.targetId, operations: proposal.operations }, signal);
    });
    if (success && id === sequence.current) setPreview(null);
  };
  return <aside className="space-y-4 rounded-xl border border-border bg-card p-4" aria-label={t("editor.chat")}>
    <h2 className="text-lg font-semibold">{t("editor.chat")}</h2>
    {mock && <p className="text-sm text-warning">{t("editor.mock")}</p>}
    {persistence.dirty && <p>{t("editor.saveFirst")}</p>}
    {!targetId && <p>{t("editor.selectText")}</p>}
    <label className="block" htmlFor="edit-instruction">{t("editor.instruction")}</label>
    <textarea id="edit-instruction" value={instruction} disabled={pending || persistence.readOnly}
      onChange={(event) => setInstruction(event.target.value)} className="w-full rounded border border-input bg-background p-3 text-foreground" rows={4} />
    {Array.from(instruction).length > 2000 && <p role="alert">{t("editor.instructionLimit")}</p>}
    <button type="button" disabled={!eligible || pending || !instruction.trim() || Array.from(instruction).length > 2000}
      onClick={() => void propose()} className="rounded bg-primary px-4 py-2 text-primary-foreground disabled:opacity-50">{pending ? t("editor.proposing") : t("editor.propose")}</button>
    {preview && <section aria-label={t("editor.previewChanges")} className="space-y-3">
      <p className="text-sm">{t("editor.source", { provider: preview.proposal.providerSource, revision: preview.proposal.baseRevision })}</p>
      <h3>{t("editor.before")}</h3><p className="whitespace-pre-wrap break-words rounded bg-muted p-2">{preview.proposal.diff.before}</p>
      <h3>{t("editor.after")}</h3><p className="whitespace-pre-wrap break-words rounded bg-accent p-2">{preview.proposal.diff.after}</p>
      {!applicable && <p>{t("editor.stale")}</p>}
      <button type="button" disabled={!applicable} onClick={() => void apply()} className="rounded bg-primary px-4 py-2 text-primary-foreground disabled:opacity-50">{t("editor.apply")}</button>
    </section>}
    {(preview || pending || failed) && <button type="button" disabled={persistence.phase === "saving"} onClick={cancel} className="ml-2 rounded border px-4 py-2">{t("editor.cancel")}</button>}
  </aside>;
}
