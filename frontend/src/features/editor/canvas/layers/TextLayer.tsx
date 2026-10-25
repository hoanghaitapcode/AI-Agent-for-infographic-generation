import React, { useEffect, useRef, useState } from "react";
import { useTranslations } from "next-intl";
import type { TextElement } from "../../types";

export interface TextLayerProps {
  element: TextElement;
  themeFontFamily?: string;
  readOnly?: boolean;
  isSelected?: boolean;
  isEditing?: boolean;
  onClick?: (e: React.MouseEvent) => void;
  onDoubleClick?: (e: React.MouseEvent) => void;
  onTextChange?: (newText: string) => void;
  onEndEdit?: () => void;
}

export const TextLayer: React.FC<TextLayerProps> = ({
  element,
  themeFontFamily,
  readOnly,
  isEditing,
  onClick,
  onDoubleClick,
  onTextChange,
  onEndEdit,
}) => {
  const t = useTranslations("canvas");
  const { frame, style, text } = element;
  const { x, y, width, height, rotation = 0, opacity = 1 } = frame;
  const { fontSize = 16, fontWeight = "400", color = "#000000", textAlign = "left" } = style;

  const [prevText, setPrevText] = useState(text);
  const [editText, setEditText] = useState(text);
  const [previousEditing, setPreviousEditing] = useState(isEditing);
  if (text !== prevText || isEditing !== previousEditing) {
    setPrevText(text);
    setPreviousEditing(isEditing);
    setEditText(text);
  }

  const inputRef = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    if (isEditing && inputRef.current) {
      inputRef.current.focus();
      inputRef.current.select();
    }
  }, [isEditing]);

  const cx = x + width / 2;
  const cy = y + height / 2;
  const transform = rotation !== 0 ? `rotate(${rotation} ${cx} ${cy})` : undefined;

  const fontFamily = themeFontFamily
    ? `"${themeFontFamily}", "Noto Sans", system-ui, sans-serif`
    : '"Noto Sans", system-ui, sans-serif';

  // SVG textAnchor & X calculation
  let textAnchor: "start" | "middle" | "end" = "start";
  let textX = x;
  if (textAlign === "center") {
    textAnchor = "middle";
    textX = cx;
  } else if (textAlign === "right") {
    textAnchor = "end";
    textX = x + width;
  }

  const lines = (text || "").split("\n");
  const lineHeight = fontSize * 1.25;

  const handleBlur = () => {
    if (!isEditing || readOnly || element.locks.content) return;
    if (onTextChange && editText !== text) {
      onTextChange(editText);
    }
    onEndEdit?.();
  };

  const handleKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === "Enter" && !e.shiftKey) {
      e.preventDefault();
      handleBlur();
    } else if (e.key === "Escape") {
      setEditText(text); // Revert
      onEndEdit?.();
    }
  };

  return (
    <g
      id={`layer-${element.id}`}
      data-element-id={element.id}
      data-element-kind="text"
      data-element-role={element.role}
      opacity={opacity}
      transform={transform}
      onClick={onClick}
      onDoubleClick={!readOnly && !element.locks.content ? onDoubleClick : undefined}
      className={`cursor-pointer transition-opacity select-none ${
        !readOnly && !element.locks.content ? "hover:opacity-90" : ""
      }`}
    >
      {isEditing && !readOnly && !element.locks.content ? (
        <foreignObject x={x} y={y} width={width} height={Math.max(height, lines.length * lineHeight + 20)}>
          <textarea
            ref={inputRef}
            aria-label={t("editText", { id: element.id })}
            data-testid={`textarea-${element.id}`}
            value={editText}
            onChange={(e) => setEditText(e.target.value)}
            onBlur={handleBlur}
            onKeyDown={handleKeyDown}
            style={{
              width: "100%",
              height: "100%",
              fontSize: `${fontSize}px`,
              fontWeight,
              fontFamily,
              color: "var(--foreground)",
              textAlign,
              backgroundColor: "var(--background)",
              border: "2px solid var(--primary)",
              borderRadius: "4px",
              padding: "4px",
              outline: "none",
              resize: "none",
              boxSizing: "border-box",
            }}
          />
        </foreignObject>
      ) : (
        <text
          x={textX}
          y={y + fontSize}
          textAnchor={textAnchor}
          fill={color}
          fontSize={fontSize}
          fontWeight={fontWeight}
          fontFamily={fontFamily}
          data-testid={`text-layer-${element.id}`}
        >
          {lines.map((line, idx) => (
            <tspan
              key={idx}
              x={textX}
              dy={idx === 0 ? 0 : lineHeight}
            >
              {line || " "}
            </tspan>
          ))}
        </text>
      )}
    </g>
  );
};
