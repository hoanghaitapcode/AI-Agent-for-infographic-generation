/**
 * Image dimension and quality specifications based on GPTi2 Store API docs.
 * 24 sizes: 8 aspect ratios × 3 resolution tiers (1K, 2K, 4K).
 * 3 quality tiers: low (standard, 50 VND), medium (balanced), high (best detail).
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
    labelVi: "Tiêu chuẩn (50đ)",
    labelEn: "Standard (50đ)",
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
 * Exact pricing table in VND for GPTi2 Store (24 sizes × 3 qualities = 72 tiers).
 * Source: GPTi2 /v1/pricing API.
 */
export const IMAGE_PRICING: Record<string, Record<ImageQuality, number>> = {
  "1024x1024": { low: 50, medium: 340, high: 1340 },
  "1536x1536": { low: 60, medium: 480, high: 1910 },
  "2048x2048": { low: 80, medium: 680, high: 2720 },
  "1280x720":  { low: 50, medium: 190, high: 730 },
  "2560x1440": { low: 50, medium: 350, high: 1400 },
  "3840x2160": { low: 80, medium: 640, high: 2540 },
  "720x1280":  { low: 50, medium: 190, high: 730 },
  "1440x2560": { low: 50, medium: 350, high: 1400 },
  "2160x3840": { low: 80, medium: 640, high: 2540 },
  "1024x768":  { low: 50, medium: 230, high: 920 },
  "2048x1536": { low: 50, medium: 430, high: 1690 },
  "3200x2400": { low: 90, medium: 800, high: 3180 },
  "768x1024":  { low: 50, medium: 230, high: 920 },
  "1536x2048": { low: 50, medium: 430, high: 1690 },
  "2400x3200": { low: 90, medium: 800, high: 3180 },
  "1536x1024": { low: 50, medium: 280, high: 1090 },
  "2400x1600": { low: 50, medium: 440, high: 1760 },
  "3360x2240": { low: 90, medium: 720, high: 2880 },
  "1024x1536": { low: 50, medium: 280, high: 1090 },
  "1600x2400": { low: 50, medium: 440, high: 1760 },
  "2240x3360": { low: 90, medium: 720, high: 2880 },
  "1280x544":  { low: 50, medium: 130, high: 500 },
  "2560x1088": { low: 50, medium: 230, high: 920 },
  "3840x1632": { low: 50, medium: 400, high: 1590 },
};

/**
 * Returns the price in VND for given size and quality.
 */
export function getImagePriceVnd(size: string, quality: ImageQuality): number {
  const norm = size.trim().toLowerCase();
  return IMAGE_PRICING[norm]?.[quality] ?? (quality === "low" ? 50 : quality === "medium" ? 340 : 1340);
}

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
