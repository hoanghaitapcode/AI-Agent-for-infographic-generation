import { ChartNoAxesCombined, FileCheck2, ImagePlus, Layers3, Lightbulb, ScanLine } from "lucide-react";
import type { SampleKind } from "./types";

export const LANDING_NAV = [
  { href: "#features", label: "features" },
  { href: "#templates", label: "templates" },
  { href: "#workflow", label: "workflow" },
] as const;
export const SAMPLE_KINDS = ["process", "data", "tips", "timeline"] as const satisfies readonly SampleKind[];
export const SAMPLE_FILTERS = ["all", ...SAMPLE_KINDS] as const;
export const FEATURE_ITEMS = [
  { key: "images", icon: ImagePlus },
  { key: "frames", icon: ScanLine },
  { key: "control", icon: FileCheck2 },
] as const;
export const WORKFLOW_ITEMS = ["idea", "design", "finish"] as const;
export const FAQ_ITEMS = ["start", "ai", "templates", "mobile"] as const;
export const PREVIEW_BARS = [35, 58, 46, 78, 95] as const;
export const POSTER_ICONS = { process: Layers3, data: ChartNoAxesCombined, tips: Lightbulb, timeline: FileCheck2 } as const;
export const PROJECT_NAME_MAX_LENGTH = 80;
