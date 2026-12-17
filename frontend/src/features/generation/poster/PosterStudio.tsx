"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Plus, Sparkles } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/common/Modal";
import { APIError, requestJson } from "@/lib/api/client";
import type { DocumentSpec } from "@/features/editor/types";
import type { NavigationState } from "@/types/navigation";
import type { useImageGeneration } from "../useImageGeneration";
import type { useImageVersions } from "../useImageVersions";
import { POSTER_LIMITS, buildBackgroundPrompt, buildPosterSpec, type PosterInput } from "./layout";
import { backgroundOf, examples, inputFromSpec, isPoster, readPlan, recoverPlan, SAMPLE, SAMPLE_URL, withBackground } from "./model";
import { PosterPreview } from "./PosterPreview";
import { usePosterPreview, type Renderer } from "./usePosterPreview";
import studio from "../generation.module.css";
import styles from "./poster.module.css";

type Props = {
  projectId: string; generation: ReturnType<typeof useImageGeneration>; base: DocumentSpec;
  history: ReturnType<typeof useImageVersions>; billing: ReactNode; status: ReactNode;
  canGenerate: boolean; pending: boolean; onGenerate: (prompt: string) => void;
  onState: (state: NavigationState) => void;
};

export function PosterStudio({ projectId, generation, base, history, billing, status, canGenerate, pending, onGenerate, onState }: Props) {
  const vi = useLocale() === "vi";
  const t = useTranslations("generation");
  const { attempt, job, busy, pollError } = generation;
  const recovered = recoverPlan(attempt?.prompt);
  const resume = recovered && attempt?.baseRevision === base.revision;
  const [source, setSource] = useState(generation.prompt);
  const [style, setStyle] = useState(recovered?.style ?? (isPoster(base) ? "" : examples.editorial.style));
  const [spec, setSpec] = useState(() => {
    if (isPoster(base)) return base;
    return buildPosterSpec(base, resume ? recovered : examples.editorial, SAMPLE);
  });
  const [dirty, setDirty] = useState(false);
  const [renderer, setRenderer] = useState<Renderer>("Canvas");
  const [planning, setPlanning] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [problem, setProblem] = useState("");
  const [seenJob, setSeenJob] = useState<string>();
  const [lastBase, setLastBase] = useState(base);
  const request = useRef<AbortController | null>(null);
  const input = inputFromSpec(spec, style);
  const preview = usePosterPreview(spec, renderer);
  const retrying = Boolean(attempt && !attempt.jobId);
  const locked = Boolean(!generation.sessionReady || planning || busy || pending || retrying || pollError);
  const saved = !dirty && isPoster(base) && spec === base;
  const asset = backgroundOf(spec) ?? SAMPLE;
  const actionError = generation.actionError === "documentChanged"
    ? vi ? "Thiết kế đã thay đổi ở phiên khác. Bản nháp vẫn ở đây. Hãy xuất PNG trước khi tải lại trang." : "This design changed elsewhere. Your draft is still here. Export it before reloading."
    : generation.actionError ? t(generation.actionError) : null;
  const result = job?.status === "succeeded" && job.jobId === attempt?.jobId && recovered ? job.resultAssetId : undefined;

  // An empty design may have acquired its first image target during submission.
  // Only adopt the revision published by our own generation/save operation.
  if (base !== lastBase) {
    setLastBase(base);
    if (isPoster(base) && base.revision > lastBase.revision) {
      setSpec(base);
      setDirty(false);
    } else if (base.revision !== spec.revision) {
      setSpec({ ...spec, revision: base.revision });
    }
  }
  if (result && job && job.jobId !== seenJob) {
    setSeenJob(job.jobId);
    if (resume) {
      // On reload, recover a new plan only once its job succeeds. Preserve
      // any manually adjusted frames if the job used the saved copy.
      const usePlan = !dirty && JSON.stringify(input) !== JSON.stringify(recovered);
      if (usePlan || asset !== result) {
        setSpec(usePlan ? buildPosterSpec(base, recovered, result) : withBackground(spec, result));
        setDirty(true);
      }
    }
  }

  useEffect(() => {
    onState({ dirty, busy: planning });
  }, [dirty, planning, onState]);
  useEffect(() => () => {
    request.current?.abort();
    onState({ dirty: false, busy: false });
  }, [onState]);

  function change(next: DocumentSpec) { setSpec(next); setDirty(true); }
  function layout(next: PosterInput, nextAsset = asset) {
    change(buildPosterSpec(base, next, nextAsset));
    setStyle(next.style);
    setProblem("");
  }
  function write(id: string, text: string) {
    change({ ...spec, elements: spec.elements.map(el => el.kind === "text" && el.id === "poster-" + id ? { ...el, text } : el) });
  }
  async function plan() {
    if (locked || request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setPlanning(true); setProblem("");
    try {
      const next = await requestJson(`/api/v1/projects/${encodeURIComponent(projectId)}/images/plan-poster`,
        { method: "POST", body: { source }, signal: controller.signal, timeoutMs: 30000 }, readPlan);
      if (!controller.signal.aborted) layout(next);
    } catch (error) {
      if (!controller.signal.aborted) setProblem(error instanceof APIError && error.code === "gemini_not_configured"
        ? vi ? "Chưa cấu hình Gemini. Bạn có thể nhập từng mục bên dưới." : "Gemini is unavailable. Enter the sections below."
        : vi ? "Không chia được nội dung. Bản nháp vẫn được giữ." : "Planning failed. Your draft is unchanged.");
    } finally { request.current = null; setPlanning(false); }
  }
  async function save() {
    if (locked || request.current || !preview.ready) return;
    const controller = new AbortController();
    request.current = controller;
    setProblem(""); setPlanning(true);
    try {
      let sample: File | undefined;
      if (asset === SAMPLE) {
        const response = await fetch(SAMPLE_URL, { signal: controller.signal });
        if (!response.ok) throw new Error();
        sample = new File([await response.blob()], "garden.jpg", { type: "image/jpeg" });
      }
      if (!controller.signal.aborted && await generation.savePoster(spec, sample)) {
        setDirty(false); setConfirm(false);
      }
    } catch { setProblem(vi ? "Không tải được nền mẫu." : "The sample image could not be loaded."); }
    finally { request.current = null; setPlanning(false); }
  }

  const structures = { sequence: vi ? "Trình tự" : "Sequence", comparison: vi ? "So sánh" : "Comparison", editorial: vi ? "Tạp chí" : "Editorial" };
  const valid = input.sections.length >= 2 && input.sections.length <= 4 && input.title.trim() && input.sections.every(s => s.heading.trim()) &&
    input.title.length <= POSTER_LIMITS.title && input.sections.every(s => s.heading.length <= POSTER_LIMITS.heading && s.body.length <= POSTER_LIMITS.body);
  return <div className={studio.body}>
    <section className={studio.promptPanel}>
      <h3 className={studio.panelHeading}>{vi ? "Nội dung và nền" : "Content and background"}</h3>
      <fieldset className={styles.stack} disabled={locked}>
        <label>{vi ? "Nội dung nguồn" : "Source material"}
          <textarea rows={3} maxLength={10000} value={source} placeholder={vi ? "Dán bài viết để Gemini chia thành 2–4 mục" : "Paste an article to create 2–4 sections"}
            onChange={e => { setSource(e.target.value); setDirty(true); }} /></label>
        <Button variant="outline" disabled={!source.trim()} onClick={plan}><Sparkles />{vi ? "Chia nội dung bằng Gemini" : "Plan with Gemini"}</Button>
        <p>{vi ? "Nhập từng mục bên dưới hoặc chọn mẫu để thử mà không gọi AI." : "Enter the sections below or try a sample without AI."}</p>
        <div className={styles.row}>
          {Object.entries(examples).map(([key, sample]) => <Button key={key} size="sm" variant="outline" aria-label={(vi ? "Mẫu " : "Sample ") + sample.title} onClick={() => layout(sample, SAMPLE)}>{sample.title}</Button>)}
        </div>
        <label>{vi ? "Tiêu đề poster" : "Poster title"}<input maxLength={POSTER_LIMITS.title} value={input.title} onChange={e => write("title", e.target.value)} /></label>
        <div className={styles.row}>
          <label>{vi ? "Bố cục" : "Layout"}<select value={input.structure} onChange={e => layout({ ...input, structure: e.target.value as PosterInput["structure"] })}>
            {Object.entries(structures).map(([id, name]) => <option key={id} value={id} disabled={id === "comparison" && input.sections.length !== 2}>{name}</option>)}
          </select></label>
          <label>{vi ? "Tông nền" : "Tone"}<select value={input.tone} onChange={e => layout({ ...input, tone: e.target.value as PosterInput["tone"] })}>
            <option value="light">{vi ? "Sáng" : "Light"}</option><option value="dark">{vi ? "Tối" : "Dark"}</option>
          </select></label>
        </div>
        <p>{vi ? "So sánh dùng đúng 2 mục. Đổi bố cục, tông hoặc số mục sẽ đặt lại khung và kiểu chữ." : "Comparison needs two sections. Changing layout, tone or section count resets frames and typography."}</p>
        {input.sections.map((section, i) => <div key={i} className={styles.section}>
          <label>{vi ? "Đề mục" : "Heading"} {i + 1}<input value={section.heading} maxLength={POSTER_LIMITS.heading} onChange={e => write("heading-" + (i + 1), e.target.value)} /></label>
          <label>{vi ? "Chú thích" : "Caption"} {i + 1}<textarea rows={2} value={section.body} maxLength={POSTER_LIMITS.body} onChange={e => write("body-" + (i + 1), e.target.value)} /></label>
          {input.sections.length > 2 && <button type="button" onClick={() => layout({ ...input, sections: input.sections.filter((_, n) => i !== n) })}>{vi ? "Xóa mục" : "Remove section"} {i + 1}</button>}
        </div>)}
        <div className={styles.row}>
          {input.structure !== "comparison" && input.sections.length < 4 && <Button variant="outline" onClick={() => layout({ ...input, sections: [...input.sections, { heading: "", body: "" }] })}><Plus />{vi ? "Thêm mục" : "Add section"}</Button>}
          <Button variant="outline" onClick={() => layout(input)}>{vi ? "Dàn lại khung" : "Refit text"}</Button>
        </div>
        <label>{vi ? "Phong cách minh họa" : "Illustration style"}<textarea rows={2} value={style} maxLength={POSTER_LIMITS.style} onChange={e => { setStyle(e.target.value); setDirty(true); }} /></label>
      </fieldset>
      {problem && <p role="alert" className={studio.error}>{problem}</p>}
      {billing}
      <p className={studio.fieldHelp}>{vi ? "Khi tạo nền, nhà cung cấp ảnh nhận tiêu đề, các mục, phong cách và vùng chừa chữ." : "Background generation sends the title, sections, style and text zones to the image provider."}</p>
      {!valid && <p role="alert" className={studio.error}>{vi ? "Cần tiêu đề và tên từng mục. Giới hạn 80 ký tự cho tiêu đề, 45 cho đề mục, 150 cho chú thích." : "Enter a title and headings. Limits are 80 characters for the title, 45 for headings and 150 for captions."}</p>}
      <Button className={studio.generateButton + " mt-3"} disabled={!canGenerate || planning || (!retrying && (!valid || !preview.ready))}
        onClick={() => onGenerate(retrying ? "" : buildBackgroundPrompt(input))}><Sparkles />{retrying ? t("retryRequest") : pending ? t("studio.creating") : vi ? "Tạo nền không chữ" : "Generate text-free background"}</Button>
      {actionError && <p role="alert" className={studio.error}>{actionError}</p>}
    </section>
    <section className={studio.resultPanel + " " + styles.preview}>
      {status}
      <div className={styles.stack}>
        <label>{vi ? "Nền đang dùng" : "Background"}<select disabled={locked} value={asset} onChange={e => change(withBackground(spec, e.target.value))}>
          <option value={SAMPLE}>{vi ? "Góc vườn · nền mẫu" : "Garden · sample"}</option>
          {asset !== SAMPLE && !history.items.some(v => v.assetId === asset) && <option value={asset}>{vi ? "Ảnh hiện tại" : "Current image"}</option>}
          {history.items.map(v => <option key={v.versionId} value={v.assetId}>{vi ? "Phiên bản" : "Version"} {v.versionNumber}</option>)}
        </select></label>
        {history.hasOlder && <Button variant="ghost" size="sm" disabled={history.loading} onClick={history.loadOlder}>{t("imageHistory.older")}</Button>}
        {history.error && <Button variant="outline" size="sm" onClick={history.retry}>{t("imageHistory.retry")}</Button>}
        <PosterPreview vi={vi} spec={spec} disabled={locked} preview={preview} renderer={renderer} setRenderer={setRenderer}
          onChange={change} onSave={() => setConfirm(true)} saved={saved} />
      </div>
      <Modal open={confirm && generation.sessionReady} onOpenChange={setConfirm} busy={planning || Boolean(busy)}
        title={vi ? "Lưu poster vào thiết kế?" : "Save this poster?"}
        description={vi ? "Ảnh nền và các lớp chữ sẽ thay thế bố cục hiện tại trong một phiên bản mới. Nội dung nguồn và lựa chọn bộ dựng chỉ dùng trong phiên này." : "The background and text layers will replace the current layout in a new revision. Source notes and renderer selection are session-only."}>
        {actionError && <p role="alert" className={studio.error}>{actionError}</p>}
        {problem && <p role="alert" className={studio.error}>{problem}</p>}
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="outline" disabled={locked} onClick={() => setConfirm(false)}>{t("cancel")}</Button>
          <Button disabled={locked || !preview.ready} onClick={save}>{vi ? "Lưu phiên bản" : "Save revision"}</Button>
        </div>
      </Modal>
    </section>
  </div>;
}
