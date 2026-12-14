import type { TextElement } from "../types";

const graphemes = typeof Intl.Segmenter === "function" ? new Intl.Segmenter(undefined, { granularity: "grapheme" }) : null;

export const textParagraphs = (text: string) => text.split(/\r\n?|\n/);

export function textStyle(element: TextElement, family?: string) {
  const { fontSize, fontWeight, color, textAlign } = element.style;
  const fontFamily = family ? `${JSON.stringify(family)}, sans-serif` : "sans-serif";
  const font = `${fontWeight} ${fontSize}px ${fontFamily}`;
  const lineHeight = fontSize * 1.25;
  const anchorX = textAlign === "center" ? element.frame.width / 2 : textAlign === "right" ? element.frame.width : 0;
  const anchor = textAlign === "center" ? "middle" : textAlign === "right" ? "end" : "start";
  return { fontSize, fontWeight, fontFamily, font, lineHeight, color, anchorX, anchor, textAlign } as const;
}

export function wrapText(text: string, width: number, measure: (line: string) => number): string[] {
  const lines: string[] = [];
  for (const paragraph of textParagraphs(text)) {
    let line = "";
    for (const word of paragraph.match(/[^\s]+|[^\S\r\n]+/gu) ?? []) {
      if (measure(line + word) <= width) {
        line += word;
        continue;
      }
      if (line) {
        lines.push(line.trimEnd());
        line = "";
      }
      // Break long tokens without splitting Vietnamese accents or emoji.
      if (!word.trim()) continue;
      if (measure(word) <= width) {
        line = word;
        continue;
      }
      const clusters = graphemes ? Array.from(graphemes.segment(word), item => item.segment) : Array.from(word);
      for (const cluster of clusters) {
        if (line && measure(line + cluster) > width) {
          lines.push(line);
          line = "";
        }
        line += cluster;
      }
    }
    lines.push(line.trimEnd());
  }
  return lines;
}
