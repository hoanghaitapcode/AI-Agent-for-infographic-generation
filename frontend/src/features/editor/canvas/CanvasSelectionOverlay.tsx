import React from "react";
import { useTranslations } from "next-intl";
import type { DocumentElement } from "../types";

export interface CanvasSelectionOverlayProps {
  element: DocumentElement;
  readOnly?: boolean;
}

export const CanvasSelectionOverlay: React.FC<CanvasSelectionOverlayProps> = ({
  element,
  readOnly,
}) => {
  const t = useTranslations("canvas");
  const { frame, locks } = element;
  const { x, y, width, height, rotation = 0 } = frame;

  const cx = x + width / 2;
  const cy = y + height / 2;
  const transform = rotation !== 0 ? `rotate(${rotation} ${cx} ${cy})` : undefined;

  const handleSize = 8;
  const isLocked = locks.position || locks.size || locks.content;

  return (
    <g
      id={`selection-overlay-${element.id}`}
      data-testid="selection-overlay"
      transform={transform}
      className="pointer-events-none select-none"
    >
      {/* Bounding box outline */}
      <rect
        x={x - 2}
        y={y - 2}
        width={width + 4}
        height={height + 4}
        fill="none"
        stroke={isLocked ? "#EF4444" : "#126B5E"}
        strokeWidth={1.5}
        strokeDasharray={isLocked ? "4 3" : undefined}
      />

      {/* Resize corner indicators when not locked and not readOnly */}
      {!readOnly && !locks.size && (
        <>
          <rect
            x={x - handleSize / 2}
            y={y - handleSize / 2}
            width={handleSize}
            height={handleSize}
            fill="#FFFFFF"
            stroke="#126B5E"
            strokeWidth={1.5}
          />
          <rect
            x={x + width - handleSize / 2}
            y={y - handleSize / 2}
            width={handleSize}
            height={handleSize}
            fill="#FFFFFF"
            stroke="#126B5E"
            strokeWidth={1.5}
          />
          <rect
            x={x - handleSize / 2}
            y={y + height - handleSize / 2}
            width={handleSize}
            height={handleSize}
            fill="#FFFFFF"
            stroke="#126B5E"
            strokeWidth={1.5}
          />
          <rect
            x={x + width - handleSize / 2}
            y={y + height - handleSize / 2}
            width={handleSize}
            height={handleSize}
            fill="#FFFFFF"
            stroke="#126B5E"
            strokeWidth={1.5}
          />
        </>
      )}

      {/* Lock badges header */}
      {isLocked && (
        <g transform={`translate(${x}, ${Math.max(16, y - 24)})`}>
          <rect
            x={0}
            y={0}
            width={
              (locks.position ? 68 : 0) +
              (locks.size ? 50 : 0) +
              (locks.content ? 64 : 0) +
              12
            }
            height={20}
            rx={4}
            ry={4}
            fill="#FEE2E2"
            stroke="#EF4444"
            strokeWidth={1}
          />
          <text
            x={6}
            y={14}
            fontSize={10}
            fontWeight="600"
            fill="#B91C1C"
            fontFamily="sans-serif"
          >
            🔒 {[
              locks.position && t("positionLock"),
              locks.size && t("sizeLock"),
              locks.content && t("contentLock"),
            ]
              .filter(Boolean)
              .join(" · ")}
          </text>
        </g>
      )}
    </g>
  );
};
