import type { DocumentSpec } from "@/features/editor/types";

export function DocumentPreview({ spec, label }: { spec: DocumentSpec; label: string }) {
  return <svg role="img" aria-label={label} viewBox={`0 0 ${spec.canvas.width} ${spec.canvas.height}`}
    className="h-full w-auto max-w-full shadow-sm" style={{ aspectRatio: `${spec.canvas.width}/${spec.canvas.height}`, backgroundColor: spec.canvas.backgroundColor }}>
    {spec.elements.map(element => {
      const { x, y, width, height, rotation = 0, opacity = 1 } = element.frame;
      return <g key={element.id} opacity={opacity} transform={`rotate(${rotation} ${x + width / 2} ${y + height / 2})`}>
        {element.kind === "shape" && (element.shapeType === "ellipse"
          ? <ellipse cx={x + width / 2} cy={y + height / 2} rx={width / 2} ry={height / 2} fill={element.style.fill} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />
          : element.shapeType === "line"
            ? <line x1={x} y1={y} x2={x + width} y2={y + height} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />
            : <rect x={x} y={y} width={width} height={height} rx={element.style.cornerRadius ?? 0} fill={element.style.fill} stroke={element.style.stroke} strokeWidth={element.style.strokeWidth} />)}
        {element.kind === "text" && <foreignObject x={x} y={y} width={width} height={height}>
          <div style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", fontFamily: `${spec.theme.fontFamily}, sans-serif`, fontSize: element.style.fontSize,
            fontWeight: element.style.fontWeight, color: element.style.color, textAlign: element.style.textAlign }}>{element.text}</div>
        </foreignObject>}
        {element.kind === "image" && <>
          <rect x={x} y={y} width={width} height={height} fill="#e2e8f0" />
          {element.assetId && <image href={`/api/v1/assets/${encodeURIComponent(element.assetId)}`} x={x} y={y} width={width} height={height}
            preserveAspectRatio={element.fit === "cover" ? "xMidYMid slice" : element.fit === "fill" ? "none" : "xMidYMid meet"}
            onError={event => { event.currentTarget.style.display = "none"; }}><title>{element.altText}</title></image>}
        </>}
      </g>;
    })}
  </svg>;
}
