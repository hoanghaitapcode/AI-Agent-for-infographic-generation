import React from "react";
import type { ShapeElement } from "../../types";

export interface ShapeLayerProps {
  element: ShapeElement;
  isSelected?: boolean;
  onClick?: (e: React.MouseEvent) => void;
}

export const ShapeLayer: React.FC<ShapeLayerProps> = ({
  element,
  onClick,
}) => {
  const { frame, style, shapeType } = element;
  const { x, y, width, height, rotation = 0, opacity = 1 } = frame;
  const { fill, stroke, strokeWidth, cornerRadius = 0 } = style;

  const cx = x + width / 2;
  const cy = y + height / 2;
  const transform = rotation !== 0 ? `rotate(${rotation} ${cx} ${cy})` : undefined;

  return (
    <g
      id={`layer-${element.id}`}
      data-element-id={element.id}
      data-element-kind="shape"
      data-shape-type={shapeType}
      opacity={opacity}
      transform={transform}
      onClick={onClick}
      className="cursor-pointer transition-opacity"
    >
      {shapeType === "rectangle" && (
        <rect
          x={x}
          y={y}
          width={width}
          height={height}
          rx={cornerRadius}
          ry={cornerRadius}
          fill={fill}
          stroke={stroke}
          strokeWidth={strokeWidth}
        />
      )}

      {shapeType === "ellipse" && (
        <ellipse
          cx={cx}
          cy={cy}
          rx={width / 2}
          ry={height / 2}
          fill={fill}
          stroke={stroke}
          strokeWidth={strokeWidth}
        />
      )}

      {shapeType === "line" && (
        <line
          x1={x}
          y1={y}
          x2={x + width}
          y2={y + height}
          stroke={stroke}
          strokeWidth={strokeWidth}
        />
      )}
    </g>
  );
};
