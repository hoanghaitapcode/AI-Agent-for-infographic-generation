import type { DocumentSpec } from "@/features/editor/types";
import type { SVGProps } from "react";
import { DocumentText } from "@/features/editor/canvas/layers/DocumentText";

export function DocumentPreview({ spec, label, emptyFrameLabel, selectedId, moveHandle, className = "h-full w-auto max-w-full shadow-sm" }: {
  spec: DocumentSpec; label: string; emptyFrameLabel?: string; selectedId?: string | null; className?: string;
  moveHandle?: Pick<SVGProps<SVGRectElement>, "onPointerDown" | "onPointerMove" | "onPointerUp" | "onLostPointerCapture">;
}) {
  const selected = spec.elements.find(element => element.id === selectedId)?.frame;
  return <svg role="img" aria-label={label} viewBox={`0 0 ${spec.canvas.width} ${spec.canvas.height}`}
    width={spec.canvas.width} height={spec.canvas.height}
    className={className} style={{ aspectRatio: `${spec.canvas.width}/${spec.canvas.height}`, backgroundColor: spec.canvas.backgroundColor }}>
    {spec.elements.map(element => {
      const { x, y, width, height, rotation = 0, opacity = 1 } = element.frame;
      return <g key={element.id} opacity={opacity} transform={`rotate(${rotation} ${x + width / 2} ${y + height / 2})`}>
        {element.kind === "shape" && (element.shapeType === "ellipse"
          ? <ellipse cx={x + width / 2} cy={y + height / 2} rx={width / 2} ry={height / 2} fill={element.style.fill} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />
          : element.shapeType === "line"
            ? <line x1={x} y1={y} x2={x + width} y2={y + height} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />
            : <rect x={x} y={y} width={width} height={height} rx={element.style.cornerRadius ?? 0} fill={element.style.fill} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />)}
        {element.kind === "text" && <DocumentText element={element} themeFontFamily={spec.theme.fontFamily} />}
        {element.kind === "image" && (element.assetId
          ? <image data-asset-id={element.assetId} aria-label={element.altText} href={`/api/v1/assets/${encodeURIComponent(element.assetId)}`} x={x} y={y} width={width} height={height}
            preserveAspectRatio={element.fit === "cover" ? "xMidYMid slice" : element.fit === "fill" ? "none" : "xMidYMid meet"}
          ><title>{element.altText}</title></image>
          : emptyFrameLabel && <rect x={x} y={y} width={width} height={height} fill="#e2e8f0" stroke="#64748b"
            strokeDasharray="3 3" vectorEffect="non-scaling-stroke"><title>{emptyFrameLabel}</title></rect>)}
      </g>;
    })}
    {selected && <rect aria-hidden="true" x={selected.x} y={selected.y} width={selected.width} height={selected.height}
      transform={`rotate(${selected.rotation ?? 0} ${selected.x + selected.width / 2} ${selected.y + selected.height / 2})`}
      fill={moveHandle ? "transparent" : "none"} stroke="#087865" strokeWidth={1.5} strokeDasharray="4 3" vectorEffect="non-scaling-stroke"
      data-move-frame={moveHandle ? selectedId : undefined}
      style={{ touchAction: moveHandle ? "none" : undefined, cursor: moveHandle ? "move" : undefined }}
      {...moveHandle} />}
  </svg>;
}
