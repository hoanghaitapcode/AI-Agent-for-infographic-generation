"use client";

import { useLayoutEffect, useState } from "react";
import { textParagraphs, textStyle, wrapText } from "../textLayout";
import type { TextElement } from "../../types";

export function DocumentText({ element, themeFontFamily, testId }: {
  element: TextElement;
  themeFontFamily?: string;
  testId?: string;
}) {
  const { x, y, width, height } = element.frame;
  const { text } = element;
  const style = textStyle(element, themeFontFamily);
  const { font } = style;
  const [layout, setLayout] = useState<{ text: string; width: number; font: string; lines: string[] }>();

  useLayoutEffect(() => {
    if (typeof CanvasRenderingContext2D === "undefined") return;
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = 1;
    const context = canvas.getContext("2d");
    if (!context) return;
    context.font = font;
    const measure = () => setLayout({ text, width, font, lines: wrapText(text, width, line => context.measureText(line).width) });
    measure();
    let active = true;
    if (document.fonts && !document.fonts.check(font, text)) {
      void document.fonts.load(font, text).then(() => { if (active) measure(); }, () => {});
    }
    return () => { active = false; };
  }, [font, text, width]);

  const lines = layout?.text === text && layout.width === width && layout.font === font ? layout.lines : textParagraphs(text);
  return <svg x={x} y={y} width={width} height={height} overflow="hidden" data-text-layer={element.id}>
    <text data-testid={testId} aria-label={text} fill={style.color} fontFamily={style.fontFamily}
      fontSize={style.fontSize} fontWeight={style.fontWeight} textAnchor={style.anchor} style={{ whiteSpace: "pre" }}>
      {lines.map((line, index) => <tspan key={index} x={style.anchorX} y={style.fontSize + index * style.lineHeight}>{line}</tspan>)}
    </text>
  </svg>;
}
