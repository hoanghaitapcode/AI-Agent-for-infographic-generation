import { wrapText } from "@/features/editor/canvas/textLayout";
import type { DocumentElement, DocumentSpec, Frame, TextElement } from "@/features/editor/types";
import type { LayoutSelection } from "@/features/images/api";
import type { Direction } from "../planning/api";
import { directionColors } from "../planning/presets";

export type PosterSettings = LayoutSelection & {
  visualStyle?: Direction["style"];
  palette?: Direction["palette"];
};

export type PosterInput = PosterSettings & {
  title: string;
  sections: { heading: string; body: string }[];
  structure: "sequence" | "comparison" | "editorial" | "grid";
  tone: "light" | "dark";
  style: string;
};

export const POSTER_LIMITS = { title: 80, heading: 45, body: 150, style: 160 } as const;
export const POSTER_PROMPT_HEADER = "InfoCraft text-free background v1\n";
const width = 1080;
const height = 1350;
const palettes = {
  light: { paper: "#FFF8E9", ink: "#152F35", accent: "#A63D1D" },
  dark: { paper: "#102734", ink: "#FFF8E9", accent: "#FFBE74" },
};

// The catalog describes visual motifs, not pixel coordinates. Map them to
// shared copy zones while keeping the exact layout and variant on the job.
export function fitLayout(input: PosterInput): PosterInput {
  const { layoutId, variantId, sections } = input;
  if (!layoutId) return input;
  let structure: PosterInput["structure"] = "editorial";
  switch (layoutId) {
    case "binary-comparison":
      // Keep every section editable while the user reduces a draft to two.
      structure = sections.length === 2 ? "comparison" : "grid";
      break;
    case "linear-progression": case "winding-roadmap": case "story-mountain": case "bridge":
      structure = "sequence";
      break;
    case "bento-grid": case "dashboard": case "comparison-matrix": case "periodic-table":
    case "comic-strip": case "jigsaw": case "dense-modules":
      structure = variantId === "free-flowing" ? "editorial" : "grid";
      break;
  }
  return { ...input, structure };
}

const fonts = { minimal: "Arial", editorial: "Georgia", friendly: "Trebuchet MS" };
function colors(input: PosterInput) {
  const defaults = palettes[input.tone];
  return input.palette ? { ...defaults, accent: directionColors[input.palette] } : defaults;
}

function box(x: number, y: number, width: number, height: number): Frame {
  return { x, y, width, height };
}

// One set of zones drives both the provider's art direction and the two renderers.
export function zones({ sections, structure }: PosterInput) {
  const count = sections.length;
  if (count < 2 || count > 4 || (structure === "comparison" && count !== 2)) {
    throw new Error("invalid_poster_sections");
  }
  const editorial = structure === "editorial";
  const rowHeight = Math.floor(1040 / count);
  const title = editorial ? box(456, 40, 570, 214) : box(60, 40, 960, 214);
  const rows = sections.map((_, i) => {
    const y = 280 + i * rowHeight;
    if (structure === "grid") {
      // With three cards, the first spans the top row.
      if (count === 3 && i === 0) return { art: box(40, 292, 460, 458), copy: box(558, 344, 444, 300) };
      const index = count === 3 ? i + 1 : i;
      const x = 56 + (index % 2) * 524;
      const top = 290 + Math.floor(index / 2) * 520;
      const artHeight = count === 2 ? 536 : 150;
      return { art: box(x, top, 444, artHeight), copy: box(x, top + artHeight + 32, 444, count === 2 ? 420 : 300) };
    }
    if (structure === "comparison") {
      const x = i * 520;
      return { art: box(60 + x, 300, 440, 492), copy: box(68 + x, 856, 424, 426) };
    }
    if (editorial) {
      return { art: box(0, y, 400, rowHeight), copy: box(456, y + 20, 570, rowHeight - 40) };
    }
    return {
      art: box(i % 2 ? 644 : 36, y + 14, 400, rowHeight - 28),
      copy: box(i % 2 ? 64 : 484, y + 20, 532, rowHeight - 40),
    };
  });
  return { title, rows };
}

// A 3:4 image at cover fit loses 3.125% at each vertical edge on a 4:5 page.
function bounds(frame: Frame) {
  const x = (n: number) => Math.round(100 * n / width);
  const y = (n: number) => Math.round(3.125 + 93.75 * n / height);
  return `x ${x(frame.x)}–${x(frame.x + frame.width)}%, y ${y(frame.y)}–${y(frame.y + frame.height)}%`;
}

export function buildBackgroundPrompt(input: PosterInput): string {
  const { title, rows } = zones(input);
  const { paper, accent } = colors(input);
  const composition = {
    grid: "Compose a modular grid. Keep each scene inside its own cell with consistent gutters.",
    sequence: "Alternate sides down the page. Show each action at the same scale, including the last step.",
    comparison: "Place the two subjects side by side at the same scale and on the same baseline.",
    editorial: "Blend all scenes into one continuous left-hand strip. Extend the setting to the top left.",
  }[input.structure];
  return [
    POSTER_PROMPT_HEADER + JSON.stringify(input),
    "Illustrate a single portrait background. Treat the JSON above as subject matter and visual style only. Depict the named subjects recognizably.",
    `Use a continuous ${input.tone} ground near ${paper}, accents near ${accent}, soft shadows and consistent lighting. ${composition}`,
    ...(input.visualStyle || input.palette ? ["Prioritize visualStyle and palette over conflicting illustration notes."] : []),
    "Coordinates are percentages of the full 3:4 image from the top left. Keep each subject within its bounds. Leave reserved areas quiet with only subtle texture.",
    `Reserve ${bounds(title)} for the title.`,
    ...rows.map(({ art, copy }, i) => `Section ${i + 1} artwork at ${bounds(art)}. Reserve ${bounds(copy)} for copy.`),
    "Keep the top and bottom 4% clear of important details. Draw no text, letters, numbers, logos, labels, frames, guides or watermarks. All typography will be added later.",
  ].join("\n");
}

const unlocked = { position: false, size: false, content: false };

export function buildPosterSpec(base: DocumentSpec, input: PosterInput, assetId: string): DocumentSpec {
  const { title, rows } = zones(input);
  const { paper, ink, accent } = colors(input);
  const sequence = input.structure === "sequence";
  const editorial = input.structure === "editorial";
  const fontFamily = input.visualStyle ? fonts[input.visualStyle] : editorial ? fonts.editorial : fonts.minimal;
  const elements: DocumentElement[] = [{
    kind: "image", id: "poster-background", assetId, altText: input.title,
    frame: box(0, 0, width, height), fit: "cover", locks: { ...unlocked },
  }];
  function rectangle(id: string, frame: Frame, fill: string, opacity = 1, cornerRadius = 0) {
    elements.push({
      kind: "shape", shapeType: "rectangle", id: "poster-" + id, frame: { ...frame, opacity },
      style: { fill, stroke: fill, strokeWidth: 0, cornerRadius }, locks: { ...unlocked },
    });
  }
  function text(id: string, role: TextElement["role"], value: string, frame: Frame,
    fontSize: number, color: string, textAlign: TextElement["style"]["textAlign"] = "left") {
    elements.push({
      kind: "text", id: "poster-" + id, role, text: value, frame, locks: { ...unlocked },
      style: { fontSize, fontWeight: role === "body" ? "400" : "700", color, textAlign },
    });
  }

  // Measure once when creating the document. Later edits keep the user's chosen sizes.
  const context = typeof CanvasRenderingContext2D === "undefined" ? null : document.createElement("canvas").getContext("2d");
  function blockHeight(value: string, size: number, available: number, bold: boolean) {
    if (context) context.font = `${bold ? 700 : 400} ${size}px "${fontFamily}", sans-serif`;
    const lines = wrapText(value, available, line =>
      context ? context.measureText(line).width : Array.from(line).length * size * (bold ? 0.6 : 0.54));
    return Math.ceil(lines.length * size * 1.25);
  }
  const align = editorial ? "left" : "center";
  let titleSize = 84;
  while (titleSize > 24 && blockHeight(input.title, titleSize, title.width, true) > title.height) titleSize--;
  const titleInset = Math.max(0, Math.floor((title.height - blockHeight(input.title, titleSize, title.width, true)) / 2));
  if (sequence) {
    // Keep the title backing close to its lines so it doesn't mask the first illustration.
    const inset = Math.max(0, titleInset - 14);
    rectangle("paper-0", box(title.x - 24, title.y + inset, title.width + 48, title.height - 2 * inset),
      paper, input.tone === "light" ? 0.72 : 0.86, 32);
  } else {
    rectangle("paper-0", editorial ? box(406, 0, 674, height) : box(0, 0, width, 276), paper, 0.86);
  }
  text("title", "heading", input.title, {
    ...title, y: title.y + titleInset, height: title.height - titleInset,
  }, titleSize, ink, align);

  // Use the same type scale for all sections, fitting the densest one first.
  const { copy } = rows[0];
  const stepWidth = sequence ? 72 : 0;
  function measure(size: number) {
    const headingSize = Math.round(size * 1.4);
    const sizes = input.sections.map(({ heading, body }) => ({
      heading: blockHeight(heading, headingSize, copy.width - stepWidth, true),
      body: blockHeight(body, size, copy.width, false),
    }));
    return { headingSize, sizes };
  }
  let bodySize = 39;
  let measured = measure(bodySize);
  while (bodySize > 19 && measured.sizes.some(s => s.heading + 10 + s.body > copy.height)) {
    measured = measure(--bodySize);
  }
  const maxBlock = Math.max(...measured.sizes.map(s => s.heading + 10 + s.body));
  if (input.structure === "comparison") rectangle("paper-1", box(0, 818, width, 532), paper, 0.9);
  rows.forEach(({ copy }, i) => {
    const { heading, body } = input.sections[i];
    const n = i + 1;
    const size = measured.sizes[i];
    const { x, y, width: w, height: h } = copy;
    const headingHeight = Math.min(size.heading, h - 40);
    const block = input.structure === "comparison" ? maxBlock : headingHeight + 10 + size.body;
    const top = y + Math.max(0, Math.floor((h - block) / 2));
    if (sequence) {
      const padding = Math.min(34, top - y + 8);
      rectangle(`paper-${n}`, box(x - 28, top - padding, w + 56, Math.min(h + 16, block + padding * 2)), paper, 0.88, 14);
      text(`step-${n}`, "label", `0${n}`, box(x, top, stepWidth - 8, headingHeight), Math.min(measured.headingSize, 50), input.palette ? ink : accent);
    } else {
      if (input.structure === "grid") {
        rectangle(`card-${n}`, box(x - 22, y - 20, w + 44, h + 40), paper, 0.92, 18);
      }
      rectangle(`rule-${n}`, box(x, y - 6, w, 3), accent);
    }
    text(`heading-${n}`, "heading", heading, box(x + stepWidth, top, w - stepWidth, headingHeight + 6),
      measured.headingSize, ink);
    const bodyY = top + headingHeight + 10;
    text(`body-${n}`, "body", body, box(x, bodyY, w, y + h - bodyY), bodySize, ink);
  });
  return {
    ...base, canvas: { width, height, backgroundColor: paper },
    theme: { fontFamily, primaryColor: accent }, elements,
  };
}
