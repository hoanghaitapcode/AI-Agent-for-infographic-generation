"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { useLocale, useTranslations } from "next-intl";
import { Plus, Sparkles } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/common/Modal";
import { APIError, requestJson } from "@/lib/api/client";
import type { DocumentSpec } from "@/features/editor/types";
import type { NavigationState } from "@/types/navigation";
import type { ImageLayout } from "@/features/images/api";
import { selectionOf, type ImageDraft } from "../layoutPrompt";
import { LayoutPicker } from "../LayoutPicker";
import { directionPalettes, directionStyles } from "../planning/presets";
import { useSavedDirection } from "./useSavedDirection";
import type { useImageGeneration } from "../useImageGeneration";
import type { useImageVersions } from "../useImageVersions";
import { POSTER_LIMITS, buildBackgroundPrompt, buildPosterSpec, fitLayout, type PosterInput, type PosterSettings } from "./layout";
import { backgroundOf, examples, inputFromSpec, isPoster, plannedPoster, readPlan, recoverPlan, settingsOf, SAMPLE, SAMPLE_URL, syncPosterCopy, withBackground } from "./model";
import { requestComposition } from "./requestComposition";
import { PosterPreview } from "./PosterPreview";
import { usePosterPreview, type Renderer } from "./usePosterPreview";
import studio from "../generation.module.css";
import styles from "./poster.module.css";

type Props = {
  projectId: string; layouts?: ImageLayout[]; generation: ReturnType<typeof useImageGeneration>; base: DocumentSpec;
  history: ReturnType<typeof useImageVersions>; billing: ReactNode; status: ReactNode;
  canGenerate: boolean; pending: boolean; onGenerate: (draft: ImageDraft) => void;
  onState: (state: NavigationState) => void;
};

export function PosterStudio({ projectId, layouts, generation, base, history, billing, status, canGenerate, pending, onGenerate, onState }: Props) {
  const vi = useLocale() === "vi";
  const t = useTranslations("generation");
  const d = useTranslations("directions");
  const savedDirection = useSavedDirection(projectId, base.documentId, generation.sessionScope);
  const { attempt, job, busy, pollError } = generation;
  const recovered = recoverPlan(attempt?.prompt);
  const resume = recovered && attempt?.baseRevision === base.revision;
  const [source, setSource] = useState(generation.prompt);
  const [settings, setSettings] = useState<PosterSettings>(() => {
    if (resume) return settingsOf(recovered);
    if (!isPoster(base)) return selectionOf(generation.imageDraft);
    return settingsOf(inputFromSpec(base, ""));
  });
  const [style, setStyle] = useState(resume ? recovered.style : isPoster(base) ? "" : examples.editorial.style);
  const [spec, setSpec] = useState(() => {
    if (isPoster(base)) return base;
    return buildPosterSpec(base, resume ? recovered : fitLayout({ ...examples.editorial, ...settings }), SAMPLE);
  });
  const [dirty, setDirty] = useState(false);
  const [renderer, setRenderer] = useState<Renderer>("Canvas");
  const [alternate, setAlternate] = useState<DocumentSpec>();
  const [composing, setComposing] = useState(false);
  const [compositionError, setCompositionError] = useState("");
  const [planning, setPlanning] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [problem, setProblem] = useState("");
  const [seenJob, setSeenJob] = useState<string>();
  const [lastBase, setLastBase] = useState(base);
  const request = useRef<AbortController | null>(null);
  const input = { ...inputFromSpec(spec, style), ...settings };
  const needsPair = input.layoutId === "binary-comparison" && input.sections.length !== 2;
  const suggestionSource = source.trim() || [input.title, ...input.sections.flatMap(s => [s.heading, s.body])].join("\n");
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
  if (result && job && recovered && job.jobId !== seenJob) {
    setSeenJob(job.jobId);
    // The job poll may finish after we have mounted the saved revision.
    // Recover its choices only for the same asset and unmodified layout.
    if (!resume && saved && asset === result && input.structure === recovered.structure) {
      setSettings({ ...settingsOf(recovered), palette: input.palette });
      setStyle(recovered.style);
    }
    if (resume) {
      // On reload, recover a new plan only once its job succeeds. Preserve
      // any manually adjusted frames if the job used the saved copy.
      const usePlan = !dirty && JSON.stringify(input) !== JSON.stringify(recovered);
      if (usePlan) { setSettings(settingsOf(recovered)); setStyle(recovered.style); }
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
  function switchRenderer(mode: Renderer) {
    if (locked || renderer === mode) return;
    if (alternate) {
      setAlternate(spec);
      setSpec(syncPosterCopy(alternate, spec));
    }
    setRenderer(mode);
  }

  async function compose() {
    if (locked || request.current || renderer !== "HTML/CSS") return;
    const controller = new AbortController();
    request.current = controller;
    setPlanning(true);
    setComposing(true);
    setCompositionError("");
    try {
      const next = await requestComposition(projectId, spec, input, preview.loadAsset, controller.signal);
      if (!controller.signal.aborted) {
        setAlternate(alternate ?? spec);
        change(next);
      }
    } catch (error) {
      if (controller.signal.aborted) return;
      if (error instanceof APIError && error.code === "gemini_not_configured") {
        setCompositionError(vi ? "Chưa cấu hình Gemini." : "Gemini is unavailable.");
      } else if (error instanceof Error && error.message === "text_overflow") {
        setCompositionError(vi ? "Chữ không vừa khung. Bản cũ vẫn còn. Hãy thử lại hoặc rút ngắn nội dung." : "Text did not fit. Your previous design is intact. Retry or shorten the copy.");
      } else {
        setCompositionError(vi ? "Chưa nhận được bố cục hợp lệ. Bản cũ vẫn còn. Vui lòng thử lại." : "Could not load a valid layout. Your previous design is intact. Please retry.");
      }
    } finally {
      request.current = null;
      setPlanning(false);
      setComposing(false);
    }
  }
  function layout(next: PosterInput, nextAsset = asset) {
    setAlternate(undefined);
    setCompositionError("");
    change(buildPosterSpec(base, fitLayout(next), nextAsset));
    setSettings(settingsOf(next));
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
        { method: "POST", body: { source, ...settings }, signal: controller.signal, timeoutMs: 30000 }, readPlan);
      if (!controller.signal.aborted) layout(plannedPoster(next, settings));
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

  const savedLayout = layouts?.find(item => item.id === savedDirection?.layoutId);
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
        <LayoutPicker projectId={projectId} layouts={layouts} draft={{ prompt: suggestionSource, ...selectionOf(input) }}
          disabled={locked} onChange={draft => layout({ ...input, ...selectionOf(draft), structure: "editorial" })} />
        {savedDirection && (!savedDirection.layoutId || savedLayout) &&
          <Button variant="outline" onClick={() => layout({ ...input, layoutId: savedLayout?.id,
            variantId: savedLayout?.variants?.find(v => v.id === savedDirection.format)?.id,
            visualStyle: savedDirection.style, palette: savedDirection.palette })}>
            {vi ? "Dùng hướng đã lưu" : "Use saved direction"} · {d(`style.${savedDirection.style}`)} · {d(`palette.${savedDirection.palette}`)}
          </Button>}
        <div className={styles.row}>
          <label>{vi ? "Phong cách" : "Style"}<select value={input.visualStyle ?? ""}
            onChange={e => layout({ ...input, visualStyle: directionStyles.find(id => id === e.target.value) })}>
            <option value="">{vi ? "Tự động" : "Auto"}</option>
            {directionStyles.map(id => <option key={id} value={id}>{d(`style.${id}`)}</option>)}
          </select></label>
          <label>{vi ? "Bảng màu" : "Palette"}<select value={input.palette ?? ""}
            onChange={e => layout({ ...input, palette: directionPalettes.find(id => id === e.target.value) })}>
            <option value="">{vi ? "Tự động" : "Auto"}</option>
            {directionPalettes.map(id => <option key={id} value={id}>{d(`palette.${id}`)}</option>)}
          </select></label>
          <label>{vi ? "Tông nền" : "Tone"}<select value={input.tone} onChange={e => layout({ ...input, tone: e.target.value as PosterInput["tone"] })}>
            <option value="light">{vi ? "Sáng" : "Light"}</option><option value="dark">{vi ? "Tối" : "Dark"}</option>
          </select></label>
        </div>
        <p>{vi ? "Bố cục định hướng AI vẽ nền. Khung chữ được căn theo trang 4:5. Đổi bố cục, phong cách, màu hoặc số mục sẽ dàn lại chữ." : "The layout guides background art. Text fits a 4:5 page. Changing layout, style, colors or section count resets text frames and typography."}</p>
        {needsPair && <p role="alert">{vi ? "So sánh cần đúng 2 mục. Xóa bớt mục hoặc chia lại bằng Gemini." : "Comparison requires two sections. Remove extras or replan with Gemini."}</p>}
        {input.sections.map((section, i) => <div key={i} className={styles.section}>
          <label>{vi ? "Đề mục" : "Heading"} {i + 1}<input value={section.heading} maxLength={POSTER_LIMITS.heading} onChange={e => write("heading-" + (i + 1), e.target.value)} /></label>
          <label>{vi ? "Chú thích" : "Caption"} {i + 1}<textarea rows={2} value={section.body} maxLength={POSTER_LIMITS.body} onChange={e => write("body-" + (i + 1), e.target.value)} /></label>
          {input.sections.length > 2 && <button type="button" onClick={() => layout({ ...input, sections: input.sections.filter((_, n) => i !== n) })}>{vi ? "Xóa mục" : "Remove section"} {i + 1}</button>}
        </div>)}
        <div className={styles.row}>
          {!needsPair && input.structure !== "comparison" && input.sections.length < 4 && <Button variant="outline" onClick={() => layout({ ...input, sections: [...input.sections, { heading: "", body: "" }] })}><Plus />{vi ? "Thêm mục" : "Add section"}</Button>}
          <Button variant="outline" onClick={() => layout(input)}>{vi ? "Dàn lại khung" : "Refit text"}</Button>
        </div>
        <label>{vi ? "Phong cách minh họa" : "Illustration style"}<textarea rows={2} value={style} maxLength={POSTER_LIMITS.style} onChange={e => { setStyle(e.target.value); setDirty(true); }} /></label>
      </fieldset>
      {problem && <p role="alert" className={studio.error}>{problem}</p>}
      {billing}
      <p className={studio.fieldHelp}>{vi ? "Khi tạo nền, nhà cung cấp ảnh nhận tiêu đề, các mục, phong cách và vùng chừa chữ." : "Background generation sends the title, sections, style and text zones to the image provider."}</p>
      {!valid && <p role="alert" className={studio.error}>{vi ? "Cần tiêu đề và tên từng mục. Giới hạn 80 ký tự cho tiêu đề, 45 cho đề mục, 150 cho chú thích." : "Enter a title and headings. Limits are 80 characters for the title, 45 for headings and 150 for captions."}</p>}
      <Button className={studio.generateButton + " mt-3"} disabled={!canGenerate || planning || (!retrying && (needsPair || !valid || !preview.ready))}
        onClick={() => onGenerate({ prompt: retrying ? "" : buildBackgroundPrompt(input), ...selectionOf(input) })}><Sparkles />{retrying ? t("retryRequest") : pending ? t("studio.creating") : vi ? "Tạo nền không chữ" : "Generate text-free background"}</Button>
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
        <PosterPreview vi={vi} spec={spec} disabled={locked} preview={preview} renderer={renderer} setRenderer={switchRenderer}
          compositionControls={renderer === "HTML/CSS" && <div className={styles.composition}>
            <div className={styles.row}>
              <Button size="sm" disabled={locked || !valid || needsPair} onClick={compose}><Sparkles />
                {composing ? vi ? "Đang dàn trang…" : "Composing…"
                  : alternate ? vi ? "Dàn lại bằng Gemini" : "Recompose with Gemini"
                  : vi ? "Dàn trang bằng Gemini" : "Compose with Gemini"}
              </Button>
              {composing && <Button size="sm" variant="ghost" onClick={() => request.current?.abort()}>{t("cancel")}</Button>}
              {alternate && <Button size="sm" variant="ghost" disabled={locked} onClick={() => {
                change(syncPosterCopy(alternate, spec)); setAlternate(undefined); setCompositionError("");
              }}>{vi ? "Dùng bố cục Canvas" : "Use Canvas layout"}</Button>}
            </div>
            <p>{vi ? "Gửi ảnh nền thu nhỏ và nội dung poster cho Gemini để dàn chữ. Giữ nguyên ảnh nền và bố cục Canvas." : "Send a background thumbnail and poster copy to Gemini to arrange the text. The image and Canvas layout stay intact."}</p>
            {compositionError && <p role="alert">{compositionError}</p>}
          </div>}
          onChange={change} onSave={() => setConfirm(true)} saved={saved} canSave={!needsPair} />
      </div>
      <Modal open={confirm && generation.sessionReady} onOpenChange={setConfirm} busy={planning || Boolean(busy)}
        title={vi ? "Lưu poster vào thiết kế?" : "Save this poster?"}
        description={alternate ? (vi ? "Chỉ bố cục đang xem và các lớp chữ của nó được lưu vào phiên bản mới. Bản so sánh chỉ có trong phiên này." : "Only the visible layout and its editable layers will be saved. The comparison is available in this session only.") : vi ? "Ảnh nền và các lớp chữ sẽ thay thế bố cục hiện tại trong một phiên bản mới. Nội dung nguồn và lựa chọn bộ dựng chỉ dùng trong phiên này." : "The background and text layers will replace the current layout in a new revision. Source notes and renderer selection are session-only."}>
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
