/**
 * Image dimension and quality specifications based on GPTi2 Store API docs.
 * 24 sizes: 8 aspect ratios × 3 resolution tiers (1K, 2K, 4K).
 * 3 quality tiers: low (standard), medium (balanced), high (best detail).
 */

export type AspectRatio =
  | "1:1"
  | "16:9"
  | "9:16"
  | "4:3"
  | "3:4"
  | "3:2"
  | "2:3"
  | "2.35:1";

export type ResolutionTier = "1k" | "2k" | "4k";

export type ImageQuality = "low" | "medium" | "high";

export interface AspectRatioConfig {
  id: AspectRatio;
  label: string;
  descriptionVi: string;
  descriptionEn: string;
  dimensions: Record<ResolutionTier, string>;
}

export const ASPECT_RATIOS: AspectRatioConfig[] = [
  {
    id: "1:1",
    label: "1:1",
    descriptionVi: "Vuông",
    descriptionEn: "Square",
    dimensions: {
      "1k": "1024x1024",
      "2k": "1536x1536",
      "4k": "2048x2048",
    },
  },
  {
    id: "16:9",
    label: "16:9",
    descriptionVi: "Ngang rộng (YouTube / Banner)",
    descriptionEn: "Landscape wide (YouTube / Banner)",
    dimensions: {
      "1k": "1280x720",
      "2k": "2560x1440",
      "4k": "3840x2160",
    },
  },
  {
    id: "9:16",
    label: "9:16",
    descriptionVi: "Dọc (Story / Reel / TikTok)",
    descriptionEn: "Portrait (Story / Reel / TikTok)",
    dimensions: {
      "1k": "720x1280",
      "2k": "1440x2560",
      "4k": "2160x3840",
    },
  },
  {
    id: "4:3",
    label: "4:3",
    descriptionVi: "Ngang chuẩn (Trình chiếu / Tablet)",
    descriptionEn: "Landscape standard (Presentation / Tablet)",
    dimensions: {
      "1k": "1024x768",
      "2k": "2048x1536",
      "4k": "3200x2400",
    },
  },
  {
    id: "3:4",
    label: "3:4",
    descriptionVi: "Dọc chuẩn (Báo chí / Bài viết)",
    descriptionEn: "Portrait standard (Print / Editorial)",
    dimensions: {
      "1k": "768x1024",
      "2k": "1536x2048",
      "4k": "2400x3200",
    },
  },
  {
    id: "3:2",
    label: "3:2",
    descriptionVi: "Ảnh chụp ngang (Máy ảnh DSLR)",
    descriptionEn: "Photo landscape (DSLR format)",
    dimensions: {
      "1k": "1536x1024",
      "2k": "2400x1600",
      "4k": "3360x2240",
    },
  },
  {
    id: "2:3",
    label: "2:3",
    descriptionVi: "Ảnh chụp dọc (Chân dung)",
    descriptionEn: "Photo portrait (Portrait format)",
    dimensions: {
      "1k": "1024x1536",
      "2k": "1600x2400",
      "4k": "2240x3360",
    },
  },
  {
    id: "2.35:1",
    label: "2.35:1",
    descriptionVi: "Cinema ngang (Điện ảnh)",
    descriptionEn: "Cinema widescreen",
    dimensions: {
      "1k": "1280x544",
      "2k": "2560x1088",
      "4k": "3840x1632",
    },
  },
];

export interface ResolutionConfig {
  id: ResolutionTier;
  label: string;
  nameVi: string;
  nameEn: string;
}

export const RESOLUTION_TIERS: ResolutionConfig[] = [
  { id: "1k", label: "1K", nameVi: "Tiêu chuẩn (1K)", nameEn: "Standard (1K)" },
  { id: "2k", label: "2K", nameVi: "Độ nét cao (2K)", nameEn: "High Definition (2K)" },
  { id: "4k", label: "4K", nameVi: "Siêu nét (4K)", nameEn: "Ultra HD (4K)" },
];

export interface QualityConfig {
  id: ImageQuality;
  labelVi: string;
  labelEn: string;
  detailVi: string;
  detailEn: string;
}

export const QUALITY_OPTIONS: QualityConfig[] = [
  {
    id: "low",
    labelVi: "Tiêu chuẩn",
    labelEn: "Standard",
    detailVi: "Nhanh nhất, tiết kiệm nhất",
    detailEn: "Fastest and most cost-effective",
  },
  {
    id: "medium",
    labelVi: "Cân bằng",
    labelEn: "Balanced",
    detailVi: "Cân bằng giữa chi tiết và tốc độ",
    detailEn: "Balanced detail and speed",
  },
  {
    id: "high",
    labelVi: "Cao cấp",
    labelEn: "High Quality",
    detailVi: "Chi tiết cao nhất (thời gian tạo lâu hơn)",
    detailEn: "Maximum detail (takes longer to generate)",
  },
];

/**
 * Formats VND amount nicely with thousand separators (e.g. "1.340 đ").
 */
export function formatPriceVnd(amount: number): string {
  return `${amount.toLocaleString("vi-VN")} đ`;
}

/**
 * Returns the exact dimension string (e.g. "2560x1440") for given aspect ratio and resolution.
 */
export function getImageDimensions(ratio: AspectRatio, resolution: ResolutionTier): string {
  const found = ASPECT_RATIOS.find(r => r.id === ratio);
  if (!found) {
    return "1024x1024";
  }
  return found.dimensions[resolution] || found.dimensions["1k"];
}

/**
 * Parses a dimension string like "2560x1440" back into AspectRatio and ResolutionTier.
 */
export function parseImageDimensions(size?: string): { ratio: AspectRatio; resolution: ResolutionTier } | null {
  if (!size) return null;
  const normalized = size.trim().toLowerCase();
  for (const ratioConfig of ASPECT_RATIOS) {
    for (const [tier, dim] of Object.entries(ratioConfig.dimensions) as [ResolutionTier, string][]) {
      if (dim.toLowerCase() === normalized) {
        return { ratio: ratioConfig.id, resolution: tier };
      }
    }
  }
  return null;
}
