import type { DocumentSpec, TextElement } from "@/features/editor/types";
import { directionColors, directionPalettes, directionStyles } from "../planning/presets";
import { fitLayout, POSTER_LIMITS, POSTER_PROMPT_HEADER, type PosterInput, type PosterSettings } from "./layout";

export const SAMPLE = "sample-garden";
export const SAMPLE_URL = "/poster/garden.jpg";

export const examples: Record<Exclude<PosterInput["structure"], "grid">, PosterInput> = {
  editorial: {
    title: "Góc vườn ban mai", structure: "editorial", tone: "light", style: "Màu nước trên giấy, ánh nắng sớm, các sắc xanh lá.",
    sections: [
      { heading: "Nắng sớm", body: "Một vệt nắng xuyên qua tán lá, chạm vào bậc thềm." },
      { heading: "Giọt sương", body: "Những hạt nước tròn lăn chậm trên mép lá non." },
      { heading: "Hương vườn", body: "Mùi đất ẩm quyện với hương hoa trong làn gió nhẹ." },
    ],
  },
  sequence: {
    title: "Giấy cũ thành giấy mới", structure: "sequence", tone: "light", style: "Tranh cắt giấy nhiều lớp, màu đất và xanh rêu.",
    sections: [
      { heading: "Thu gom", body: "Phân loại giấy cũ và loại bỏ tạp chất." },
      { heading: "Nghiền bột", body: "Nghiền giấy với nước để tạo thành bột giấy." },
      { heading: "Ép và sấy", body: "Ép bột thành tấm rồi sấy khô để tạo giấy mới." },
    ],
  },
  comparison: {
    title: "Hai cách pha cà phê", structure: "comparison", tone: "dark", style: "Tranh tĩnh vật với hạt cà phê, ly thủy tinh và ánh đèn ấm.",
    sections: [
      { heading: "Pha phin", body: "Nước nóng thấm qua lớp cà phê trong phin, từng giọt rơi xuống ly." },
      { heading: "Ủ lạnh", body: "Ngâm cà phê trong nước lạnh nhiều giờ rồi lọc bỏ bã." },
    ],
  },
};

export function readPlan(value: unknown): PosterInput {
  const input = value as PosterInput;
  function fits(text: unknown, length: number) {
    return typeof text === "string" && !text.includes("\0") && Array.from(text).length <= length;
  }
  if (!input || !["sequence", "comparison", "editorial", "grid"].includes(input.structure) ||
    (input.visualStyle !== undefined && !directionStyles.includes(input.visualStyle)) ||
    (input.palette !== undefined && !directionPalettes.includes(input.palette)) ||
    (input.styleId !== undefined && !fits(input.styleId, 64)) ||
    (input.layoutId !== undefined && !fits(input.layoutId, 64)) ||
    (input.variantId !== undefined && (!input.layoutId || !fits(input.variantId, 64))) ||
    !["light", "dark"].includes(input.tone) || !fits(input.title, POSTER_LIMITS.title) || !input.title.trim() ||
    !fits(input.style, POSTER_LIMITS.style) || !Array.isArray(input.sections) || input.sections.length < 2 ||
    input.sections.length > (input.structure === "comparison" ? 2 : 4) ||
    !input.sections.every(section => section && fits(section.heading, POSTER_LIMITS.heading) &&
      section.heading.trim() && fits(section.body, POSTER_LIMITS.body))) throw new Error("invalid_poster");
  return input;
}

// Some layout references explicitly ask the planner to number steps. The
// renderer adds those labels itself. Never strip individual dates or quantities.
export function plannedPoster(plan: PosterInput, settings: PosterSettings): PosterInput {
  const input = fitLayout({ ...plan, ...settings });
  if (input.structure !== "sequence") return input;
  const prefixes = input.sections.map(s => /^(?:Bước\s+|Step\s+)?0?(\d)[.):]\s+(?=\S)/iu.exec(s.heading));
  if (!prefixes.every((m, i) => m && Number(m[1]) === i + 1)) return input;
  return { ...input, sections: input.sections.map((s, i) =>
    ({ ...s, heading: s.heading.slice(prefixes[i]![0].length) })) };
}

export function settingsOf({ layoutId, variantId, styleId, palette, visualStyle }: PosterSettings): PosterSettings {
  return { layoutId, variantId, styleId, palette, visualStyle };
}

export function recoverPlan(prompt?: string) {
  if (!prompt?.startsWith(POSTER_PROMPT_HEADER)) return;
  try { return readPlan(JSON.parse(prompt.slice(POSTER_PROMPT_HEADER.length).split("\n", 1)[0])); }
  catch { return; }
}

export function isPoster(spec?: DocumentSpec | null) {
  const first = spec?.elements[0];
  return Boolean(first?.kind === "image" && first.id === "poster-background" && first.assetId);
}

export function backgroundOf(spec: DocumentSpec) {
  const first = spec.elements[0];
  return first?.kind === "image" ? first.assetId : null;
}

export function withBackground(spec: DocumentSpec, assetId: string, imageVersionId?: string): DocumentSpec {
  return { ...spec, elements: spec.elements.map(element => element.kind === "image" && element.id === "poster-background"
    ? { ...element, assetId, imageVersionId } : element) };
}

// Copy is always read from the live document, including edits made in the Layers tab.
export function inputFromSpec(spec: DocumentSpec, style: string): PosterInput {
  const text = spec.elements.filter((el): el is TextElement => el.kind === "text");
  const get = (id: string) => text.find(el => el.id === "poster-" + id);
  // Layer order is a paint order. Source fields always use their numbered slots.
  const sections = text.filter(el => /^poster-heading-\d+$/.test(el.id))
    .sort((a, b) => a.id.localeCompare(b.id)).map(el =>
    ({ heading: el.text, body: get(el.id.replace("poster-heading-", "body-"))?.text ?? "" }));
  return {
    title: get("title")?.text ?? "", sections, style,
    palette: directionPalettes.find(id => directionColors[id] === spec.theme.primaryColor.toLowerCase()),
    structure: text.some(el => el.id.startsWith("poster-step-")) ? "sequence" : spec.elements.some(el => el.id === "poster-card-1") ? "grid" :
      spec.elements.some(el => el.id === "poster-paper-1") ? "comparison" : "editorial",
    tone: spec.canvas.backgroundColor.toLowerCase() === "#102734" ? "dark" : "light",
  };
}

// Once template slots have been deleted, keep the remaining layers as a
// freeform document. A partial outline must never be sent back as a full plan.
export function hasTemplate(spec: DocumentSpec, input: PosterInput) {
  const ids = new Set(spec.elements.map(el => el.id));
  return ids.has("poster-title") && input.sections.length >= 2 &&
    (input.structure !== "comparison" || input.sections.length === 2) &&
    input.sections.every((_, i) => ids.has("poster-heading-" + (i + 1)) && ids.has("poster-body-" + (i + 1)) &&
      (input.structure !== "sequence" || ids.has("poster-step-" + (i + 1)))) &&
    !spec.elements.some(el => /^poster-(heading|step|body)-\d+$/.test(el.id) && Number(el.id.split("-")[2]) > input.sections.length);
}

export function customLayers(spec: DocumentSpec) {
  return spec.elements.filter(el => el.kind === "text" && el.id.startsWith("poster-custom-"));
}

export function hasLocks(spec: DocumentSpec) {
  return spec.elements.some(el => el.locks.content || el.locks.size || el.locks.position);
}

// Only content and the background travel between two independently edited
// layouts. Preserve each renderer's frames, typography and decorations.
export function syncPosterCopy(target: DocumentSpec, source: DocumentSpec): DocumentSpec {
  const copy = new Map(source.elements.flatMap(el => el.kind === "text" ? [[el.id, el.text] as const] : []));
  const asset = backgroundOf(source);
  const version = source.elements[0]?.kind === "image" ? source.elements[0].imageVersionId : undefined;
  let changed = target.revision !== source.revision;
  const elements = target.elements.map(el => {
    if (el.kind === "image" && el.id === "poster-background" && asset && (asset !== el.assetId || version !== el.imageVersionId)) {
      changed = true;
      return { ...el, assetId: asset, imageVersionId: version };
    }
    const text = copy.get(el.id);
    if (el.kind !== "text" || el.locks.content || text === undefined || el.text === text) return el;
    changed = true;
    return { ...el, text };
  });
  return changed ? { ...target, revision: source.revision, elements } : target;
}
