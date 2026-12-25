import { previewThemes } from "./designPreviewThemes";

export const sampleRatios = ["1:1", "4:5", "9:16", "16:9"] as const;
export type SampleRatio = typeof sampleRatios[number];
type Language = "vi" | "en";
type Layout = (variant: string) => string;

const artwork = [
  "M-9-8H9V8H-9ZM-5-12V-8M0-12V-8M5-12V-8M-5 8V12M0 8V12M5 8V12M-13-4H-9M-13 3H-9M9-4H13M9 3H13M-4-3H4V3H-4Z",
  "M0-12 3-3 12 0 3 3 0 12-3 3-12 0-3-3ZM8-11V-5M5-8H11",
  "M-9-7H9V4H2L-5 11V4H-9ZM-5-2H5M-5 1H1",
  "M0-11 9-7V0Q8 7 0 11-8 7-9 0V-7ZM-4 0-1 3 5-4",
];

const copy = {
  vi: {
    title: "Thời đại AI",
    subtitle: "Cách AI học, sáng tạo và hỗ trợ con người",
    topics: ["Dữ liệu", "Mô hình", "Ứng dụng", "Kiểm chứng"],
    captions: ["Học từ ví dụ", "Nhận ra mẫu", "Hỗ trợ công việc", "Con người rà soát"],
    then: "Trước AI tạo sinh", now: "Với AI tạo sinh", shared: "Phối hợp", manual: "Soạn bản nháp", assisted: "Gợi ý bản nháp",
    visible: "Kết quả nhìn thấy", hidden: "Nền tảng bên dưới", from: "Ý tưởng", to: "Kết quả",
  },
  en: {
    title: "The AI era",
    subtitle: "How AI learns, creates and supports people",
    topics: ["Data", "Models", "Applications", "Verification"],
    captions: ["Learn from examples", "Recognize patterns", "Support daily work", "People review"],
    then: "Before generative AI", now: "With generative AI", shared: "Collaboration", manual: "Write a first draft", assisted: "Suggest a first draft",
    visible: "Visible output", hidden: "What supports it", from: "Idea", to: "Result",
  },
};

const sizes: Record<SampleRatio, readonly [number, number]> = {
  "1:1": [600, 600], "4:5": [600, 750], "9:16": [540, 960], "16:9": [960, 540],
};

export function aiSampleSvg(layoutId: string, styleId: string, variant = "", locale: Language = "vi", ratio: SampleRatio = "4:5") {
  const style = Object.hasOwn(previewThemes, styleId) ? previewThemes[styleId] : undefined;
  if (!style) return null;
  const words = copy[locale];
  const { ink, paper, colors, radius, finish, texture } = style;
  const [width, height] = sizes[ratio];
  const font = style.font ?? "Segoe UI, Arial, sans-serif";
  const scale = Math.min(width / 600, height / 510);
  const top = (height - 510 * scale) / 2;
  const left = (width - 600 * scale) / 2;
  const outline = finish === "sketch" ? ' stroke-dasharray="5 2"' : "";
  const node = (x: number, y: number, r: number, i: number) =>
    `<circle cx="${x}" cy="${y}" r="${r}" fill="${colors[i]}" stroke="${ink}" stroke-width="2"/>`;
  const text = (x: number, y: number, value: string, size = 18, weight = 700, align = "middle") =>
    `<text x="${x}" y="${y}" font-size="${size}" font-weight="${weight}" text-anchor="${align}">${value}</text>`;
  const line = (d: string, thickness = 2, dashed = false) =>
    `<path d="${d}" fill="none" stroke="${ink}" stroke-width="${thickness}" stroke-linejoin="round" stroke-linecap="round"${dashed ? ' stroke-dasharray="5 5"' : outline}/>`;
  const shape = (d: string, i: number, opacity = 1) =>
    `<path d="${d}" fill="${colors[i]}" fill-opacity="${opacity}" stroke="${ink}" stroke-width="2" stroke-linejoin="round"${outline}/>`;
  const arrow = (x: number, y: number) => line(`M${x - 7} ${y - 5}l7 5-7 5`);
  const glyph = (x: number, y: number, index: number, factor = 1) => {
    if (finish === "pixel") {
      const pixels = [
        "M-9-9H9V9H-9ZM-4-4H4V4H-4Z", "M-3-12H3V-3H12V3H3V12H-3V3H-12V-3H-3Z",
        "M-12-8H12V6H2V11H-4V6H-12Z", "M-8-9H8V5H5V8H2V11H-2V8H-5V5H-8Z",
      ];
      return `<path d="${pixels[index]}" transform="translate(${x} ${y}) scale(${factor})" fill="${ink}" fill-rule="evenodd"/>`;
    }
    return `<path d="${artwork[index]}" transform="translate(${x} ${y}) scale(${factor})" fill="none" stroke="${ink}" stroke-width="1.9" stroke-linejoin="round" stroke-linecap="round"/>`;
  };
  function panel(x: number, y: number, w: number, h: number, i: number, label = words.topics[i], detail = words.captions[i]) {
    const rect = (dx: number, dy: number, fill: string, opacity = 1) =>
      `<rect x="${x + dx}" y="${y + dy}" width="${w}" height="${h}" rx="${Math.min(radius, h / 3)}" fill="${fill}" opacity="${opacity}" stroke="${ink}" stroke-width="1.7"${outline}/>`;
    const backing = finish === "raised" ? rect(4, 5, ink, .32) : "";
    const fold = finish === "folded" ? line(`M${x + w - 25} ${y}l25 25h-25z`) : "";
    const station = finish === "route" ? node(x + 16, y + 16, 5, i) : "";
    const icon = h >= 91 ? glyph(x + w / 2, y + h / 2 - 22, i, 1.12) : "";
    return backing + rect(0, 0, colors[i]) + fold + station + icon +
      text(x + w / 2, y + h / 2 + (icon ? 9 : -2), label, w < 132 ? 13 : 17) +
      text(x + w / 2, y + h / 2 + (icon ? 28 : 16), detail, w < 132 ? 10 : 12, 500);
  }
  const quad = (render: (i: number) => string) => [0, 1, 2, 3].map(render).join("");
  const hub = (x: number, y: number, radius: number) =>
    node(x, y, radius, 1) + glyph(x, y - 11, 0, 1.55) + text(x, y + 23, "AI", 23);
  const route = (winding: boolean) => {
    const anchors = winding ? [224, 332, 224, 332] : [275, 275, 275, 275];
    const year = ["1950", "1997", "2012", "2022"];
    const timelineLabels = locale === "vi" ? ["Phép thử Turing", "Deep Blue", "AlexNet", "ChatGPT"] : ["Turing test", "Deep Blue", "AlexNet", "ChatGPT"];
    const sequential = [87, 229, 371, 513];
    const track = winding ? "M87 224C162 224 154 332 229 332S296 224 371 224 438 332 513 332" : "M87 275H513";
    return line(track, finish === "route" ? 8 : 4) + (!winding ? [158, 300, 442].map(x => arrow(x, 275)).join("") : "") +
      quad(i => {
        const x = sequential[i], y = anchors[i], above = i % 2 === 0;
        return node(x, y, 18, i) + text(x, y + 4, variant === "timeline" ? year[i] : String(i + 1), 11) +
          panel(x - 65, y + (above ? -102 : 27), 130, 72, i, variant === "timeline" ? timelineLabels[i] : words.topics[i], variant === "timeline" ? "" : words.captions[i]);
      });
  };
  const layouts: Record<string, Layout> = {
    "bento-grid": () => panel(34, 151, 273, 151, 0) + panel(32, 319, 275, 117, 2) + panel(324, 151, 243, 105, 1) + panel(324, 273, 243, 163, 3),
    "linear-progression": () => route(false),
    "winding-roadmap": () => route(true),
    "binary-comparison": () => {
      const labels = variant === "pro-con"
        ? (locale === "vi" ? ["Cơ hội", "Rủi ro", "Tiết kiệm thao tác", "Thông tin sai"] : ["Benefits", "Risks", "Less routine work", "Incorrect output"])
        : [words.then, words.now, words.manual, words.assisted];
      return line("M300 159V419", 1, true) + panel(40, 167, 238, 246, 0, labels[0], labels[2]) +
        panel(322, 167, 238, 246, 1, labels[1], labels[3]) + arrow(305, 288);
    },
    "dashboard": () => quad(i => panel(39 + i % 2 * 266, 153 + Math.floor(i / 2) * 144, 255, 127, i, `0${i + 1} · ${words.topics[i]}`)),
    "comparison-matrix": () => {
      const marks = [["●", "●", "○", "○"], ["○", "●", "●", "●"]];
      return shape("M44 169H556V423H44Z", 0) + line("M44 224H556M44 274H556M44 324H556M44 374H556M234 169V423M396 169V423", 1) +
        text(316, 204, words.then, 13) + text(476, 204, words.now, 13) +
        quad(i => text(62, 256 + i * 50, words.topics[i], 16, 700, "start") +
          text(316, 256 + i * 50, marks[0][i], 17) + text(476, 256 + i * 50, marks[1][i], 17));
    },
    "hierarchical-layers": () => variant === "concentric" ?
      [3, 2, 1, 0].map(i => node(300, 290, 39 + i * 32, i) + text(300, 294 - i * 33 - (i > 0 ? 19 : 0), words.topics[i], 14)).join("") :
      quad(i => {
        const w = 97 + i * 77, y = 160 + i * 61;
        return shape(`M${300 - w / 2} ${y}h${w}l26 48h-${w + 52}Z`, i) + text(300, y + 31, words.topics[i], 17);
      }),
    "tree-branching": () => line("M300 219V258M94 310V258H506V310M230 258V310M370 258V310") +
      hub(300, 183, 45) + quad(i => panel(32 + i * 138, 310, 122, 106, i)),
    "hub-spoke": () => line("M255 262 194 222M345 262 405 222M255 312 194 357M345 312 405 357", 3) +
      hub(300, 287, 62) + quad(i => panel(i % 2 ? 402 : 33, i < 2 ? 172 : 323, 165, 89, i)),
    "structural-breakdown": () => variant === "cross-section" ?
      shape("M67 169H533V416H67Z", 0) + quad(i => shape(`M${77 + i * 111} 180h105v225h-105Z`, i) + glyph(130 + i * 111, 259, i) + text(130 + i * 111, 312, words.topics[i], 13)) :
      quad(i => {
        const y = 180 + i * 69;
        return shape(`M80 ${y}l116-30 132 30-132 35Z`, i) + line(`M327 ${y}h38`, 1.5, true) +
          text(380, y + 5, words.topics[i], 17, 700, "start") + text(380, y + 23, words.captions[i], 12, 500, "start");
      }),
    "iceberg": () => shape("M192 250 279 150 318 173 408 250Z", 0) + shape("M169 251H437L350 375 285 439 237 382Z", 1) +
      line("M42 250H555", 2, true) + text(300, 223, words.topics[2], 17) +
      text(298, 289, words.topics[3], 16) + text(292, 330, words.topics[1], 16) + text(288, 373, words.topics[0], 16) +
      text(51, 235, words.visible, 13, 700, "start") + text(51, 277, words.hidden, 13, 700, "start"),
    "bridge": () => line("M61 327H539M86 326V263Q300 123 514 263V326M176 216V326M300 193V326M424 216V326", 3) +
      text(85, 357, words.from, 17) + text(515, 357, words.to, 17) +
      quad(i => node(135 + i * 110, 326, 15, i) + text(135 + i * 110, 330, String(i + 1), 11) + text(135 + i * 110, 397, words.topics[i], 13)),
    "funnel": () => quad(i => {
      const w = 432 - i * 87, y = 155 + i * 68;
      return shape(`M${300 - w / 2} ${y}h${w}l-37 54h-${w - 74}Z`, i) + text(300, y + 34, words.topics[i], 17);
    }),
    "isometric-map": () => {
      const points = [[167, 236], [402, 236], [194, 366], [425, 366]];
      return line("M167 236 425 366M402 236 194 366", 2, true) + quad(i => {
        const [x, y] = points[i];
        return shape(`M${x - 95} ${y}l95-40 95 40-95 40Z`, i) +
          shape(`M${x - 95} ${y}v11l95 40 95-40v-11l-95 40Z`, i, .72) +
          glyph(x, y - 14, i, .85) + text(x, y + 16, `${variant === "coordinate-labeled" ? String.fromCharCode(65 + i) + " · " : ""}${words.topics[i]}`, 14);
      });
    },
    "periodic-table": () => quad(i => {
      const x = 31 + i * 137;
      const symbols = ["Da", "Mo", "Ap", "Ve"];
      return shape(`M${x} 205h127v145h-127Z`, i) + text(x + 12, 227, String(i + 1), 12, 600, "start") +
        text(x + 63, 282, symbols[i], 34, 800) + text(x + 63, 325, words.topics[i], 14);
    }),
    "comic-strip": () => quad(i => {
      const x = 28 + i * 138;
      return shape(`M${x} 172h130v241h-130Z`, i) + text(x + 15, 198, String(i + 1), 15) +
        glyph(x + 65, 267, i, 2.4) + line(`M${x} 328h130`) + text(x + 65, 359, words.topics[i], 14) + text(x + 65, 382, words.captions[i], 10, 500);
    }),
    "story-mountain": () => shape("M42 391 130 326 272 190 358 241 550 391Z", 1, .66) +
      line("M71 362 201 258 272 190 368 249 527 372", 4) +
      [[89, 348], [201, 258], [273, 191], [448, 310]].map(([x, y], i) =>
        node(x, y, 13, i) + text(x, y - 23, words.topics[i], 16)).join(""),
    "jigsaw": () => {
      const pieces = ["M0 0H133V41q44-13 44 12t-44 12v41H87q13 41-12 41t-12-41H0Z",
        "M133 0h133v106h-46q13-41-12-41t-12 41h-63V65q44 13 44-12t-44-12Z",
        "M0 106h63q-13 41 12 41t12-41h46v41q-44-13-44 12t44 12v41H0Z",
        "M133 106h63q-13-41 12-41t12 41h46v106H133v-41q-44 13-44-12t44-12Z"];
      return `<g transform="translate(167 172)">` + quad(i => shape(pieces[i], i) +
        text(65 + i % 2 * 135, 57 + Math.floor(i / 2) * 106, words.topics[i], 16)) + "</g>";
    },
    "venn-diagram": () => `<circle cx="226" cy="282" r="130" fill="${colors[0]}" fill-opacity=".75" stroke="${ink}"/><circle cx="374" cy="282" r="130" fill="${colors[2]}" fill-opacity=".67" stroke="${ink}"/>` +
      text(179, 275, words.topics[0], 17) + text(179, 300, words.topics[1], 15) +
      text(300, 290, words.shared, 13) + text(427, 275, words.topics[2], 17) + text(427, 300, words.topics[3], 15),
    "circular-flow": () => line("M300 182A113 113 0 1 1 299 182", finish === "route" ? 7 : 3) + hub(300, 294, 44) +
      [[300, 176], [447, 292], [300, 412], [153, 292]].map(([x, y], i) => panel(x - 64, y - 34, 128, 68, i)).join("") +
      line("M371 208l10 2-3-10M384 362l-2 11 11-2M224 379l-10-2 3 10M216 223l2-11-11 2", 2),
    "dense-modules": () => {
      if (variant === "free-flowing") {
        return line("M121 243 237 306 368 241 485 305", 2, true) +
          quad(i => panel(37 + i * 135, 167 + (i % 2) * 101, 125, 125, i));
      }
      if (variant === "grid-cell") {
        return quad(i => panel(40 + i % 2 * 260, 156 + Math.floor(i / 2) * 138, 260, 138, i));
      }
      return quad(i => panel(35, 154 + i * 72, 530, 61, i,
        variant === "coordinate-labeled" ? `A0${i + 1} · ${words.topics[i]}` : words.topics[i]));
    },
  };
  if (!Object.hasOwn(layouts, layoutId)) return null;
  const texturePath = {
    grid: '<path d="M0 18V0H18" fill="none" stroke="currentColor"/>',
    dots: '<circle cx="2" cy="2" r="1.4" fill="currentColor"/>',
    paper: '<path d="M2 5h3m5 9h4M13 4h2M5 13h1" stroke="currentColor"/>',
    lines: '<path d="M0 17H18" stroke="currentColor"/>',
  }[texture];
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}" lang="${locale}"><title>${words.title}</title>
    <defs><pattern id="texture" width="18" height="18" patternUnits="userSpaceOnUse" color="${ink}">${texturePath}</pattern></defs>
    <rect width="100%" height="100%" fill="${paper}"/><rect width="100%" height="100%" fill="url(#texture)" opacity=".13"/>
    <g transform="translate(${left} ${top}) scale(${scale})" font-family="${font}" fill="${ink}">
      ${text(300, 73, words.title, 53, 850)}${text(300, 106, words.subtitle, 16, 600)}
      ${line("M35 126H565", 2)}
      ${layouts[layoutId](variant)}
      ${line("M35 467H565", 1, true)}
      ${quad(i => node(267 + i * 22, 486, 4, i))}
    </g></svg>`;
}
