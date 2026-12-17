import type { DocumentSpec, TextElement } from "@/features/editor/types";
import { POSTER_LIMITS, POSTER_PROMPT_HEADER, type PosterInput } from "./layout";

export const SAMPLE = "sample-garden";
export const SAMPLE_URL = "/poster/garden.jpg";

export const examples: Record<PosterInput["structure"], PosterInput> = {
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
  if (!input || !["sequence", "comparison", "editorial"].includes(input.structure) ||
    !["light", "dark"].includes(input.tone) || !fits(input.title, POSTER_LIMITS.title) || !input.title.trim() ||
    !fits(input.style, POSTER_LIMITS.style) || !Array.isArray(input.sections) || input.sections.length < 2 ||
    input.sections.length > (input.structure === "comparison" ? 2 : 4) ||
    !input.sections.every(section => section && fits(section.heading, POSTER_LIMITS.heading) &&
      section.heading.trim() && fits(section.body, POSTER_LIMITS.body))) throw new Error("invalid_poster");
  return input;
}

export function recoverPlan(prompt?: string) {
  if (!prompt?.startsWith(POSTER_PROMPT_HEADER)) return;
  try { return readPlan(JSON.parse(prompt.slice(POSTER_PROMPT_HEADER.length).split("\n", 1)[0])); }
  catch { return; }
}

export function isPoster(spec?: DocumentSpec | null) {
  const first = spec?.elements[0];
  return Boolean(first?.kind === "image" && first.id === "poster-background" && first.assetId &&
    spec?.elements.some(element => element.kind === "text" && element.id === "poster-title"));
}

export function backgroundOf(spec: DocumentSpec) {
  const first = spec.elements[0];
  return first?.kind === "image" ? first.assetId : null;
}

export function withBackground(spec: DocumentSpec, assetId: string): DocumentSpec {
  return { ...spec, elements: spec.elements.map(element => element.kind === "image" && element.id === "poster-background"
    ? { ...element, assetId } : element) };
}

// Copy is always read from the live document, including edits made in the Layers tab.
export function inputFromSpec(spec: DocumentSpec, style: string): PosterInput {
  const text = spec.elements.filter((el): el is TextElement => el.kind === "text");
  const get = (id: string) => text.find(el => el.id === "poster-" + id);
  const sections = text.filter(el => /^poster-heading-\d+$/.test(el.id)).map(el =>
    ({ heading: el.text, body: get(el.id.replace("poster-heading-", "body-"))?.text ?? "" }));
  return {
    title: get("title")?.text ?? "", sections, style,
    structure: get("step-1") ? "sequence" : spec.elements.some(el => el.id === "poster-paper-1") ? "comparison" : "editorial",
    tone: spec.canvas.backgroundColor.toLowerCase() === "#102734" ? "dark" : "light",
  };
}
