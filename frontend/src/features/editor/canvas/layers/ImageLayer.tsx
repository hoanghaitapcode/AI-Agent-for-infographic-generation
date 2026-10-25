import React, { useState } from "react";
import { useTranslations } from "next-intl";
import type { ImageElement } from "../../types";

export interface ImageLayerProps {
  element: ImageElement;
  assetBaseUrl?: string;
  isSelected?: boolean;
  onClick?: (e: React.MouseEvent) => void;
}

export const ImageLayer: React.FC<ImageLayerProps> = ({
  element,
  assetBaseUrl = "/api/v1/assets",
  onClick,
}) => {
  const t = useTranslations("canvas");
  const { frame, assetId, fit, altText } = element;
  const { x, y, width, height, rotation = 0, opacity = 1 } = frame;

  const cx = x + width / 2;
  const cy = y + height / 2;
  const transform = rotation !== 0 ? `rotate(${rotation} ${cx} ${cy})` : undefined;

  // Map fit to SVG preserveAspectRatio
  const preserveAspectRatio =
    fit === "cover" ? "xMidYMid slice" : fit === "fill" ? "none" : "xMidYMid meet";

  const imageUrl = assetId ? `${assetBaseUrl}/${encodeURIComponent(assetId)}` : null;
  const [failedUrl, setFailedUrl] = useState<string | null>(null);
  const failed = imageUrl !== null && failedUrl === imageUrl;
  const isPlaceholder = !assetId || failed;

  return (
    <g
      id={`layer-${element.id}`}
      data-element-id={element.id}
      data-element-kind="image"
      data-is-placeholder={isPlaceholder ? "true" : "false"}
      opacity={opacity}
      transform={transform}
      onClick={onClick}
      className="cursor-pointer transition-opacity"
    >
      {isPlaceholder ? (
        // Placeholder representation
        <g data-testid={`image-placeholder-${element.id}`}>
          {/* Background */}
          <rect
            x={x}
            y={y}
            width={width}
            height={height}
            rx={8}
            ry={8}
            fill="var(--muted)"
            stroke="var(--border)"
            strokeWidth={1.5}
            strokeDasharray="6 4"
          />

          {/* Photo placeholder icon in center */}
          <g transform={`translate(${cx - 24}, ${cy - 36})`} opacity={0.6}>
            <rect
              x={0}
              y={0}
              width={48}
              height={40}
              rx={6}
              ry={6}
              fill="none"
              stroke="var(--muted-foreground)"
              strokeWidth={2}
            />
            <circle cx={15} cy={14} r={4} fill="var(--muted-foreground)" />
            <path
              d="M 6 32 L 20 18 L 30 28 L 36 22 L 42 32 Z"
              fill="var(--muted-foreground)"
            />
          </g>

          {/* Label / AltText */}
          <text
            x={cx}
            y={cy + 18}
            textAnchor="middle"
            fill="var(--foreground)"
            fontSize={13}
            fontWeight="500"
            fontFamily="sans-serif"
          >
            {failed ? t("imageUnavailable") : altText || t("imagePlaceholder")}
          </text>
          <text
            x={cx}
            y={cy + 36}
            textAnchor="middle"
            fill="var(--muted-foreground)"
            fontSize={11}
            fontFamily="sans-serif"
          >
            {failed ? altText : t("noAsset")}
          </text>
        </g>
      ) : (
        // Real image
        <image
          key={imageUrl}
          data-asset-id={assetId}
          aria-label={altText}
          x={x}
          y={y}
          width={width}
          height={height}
          href={imageUrl!}
          onError={() => setFailedUrl(imageUrl)}
          preserveAspectRatio={preserveAspectRatio}
        />
      )}
    </g>
  );
};
