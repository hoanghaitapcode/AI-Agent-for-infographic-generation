import { FolderOpen, LayoutTemplate, MonitorPlay } from "lucide-react";
import { ROUTES } from "@/lib/constants/routes";

export const PROJECT_PAGE_SIZE = 12;
export const PROJECT_API_DEFAULT_PAGE_SIZE = 20;
export const PROJECT_NAME_MAX_LENGTH = 120;
export const RECENT_WINDOW_MS = 7 * 24 * 60 * 60 * 1000;
export const PROJECT_FILTERS = ["all", "recent"] as const;
export const PROJECT_SORTS = ["updated", "name"] as const;
export const PROJECT_SKELETONS = [0, 1, 2, 3, 4, 5, 6, 7] as const;
export const THUMBNAIL_ROOT_MARGIN = "120px";
export const DASHBOARD_NAV = [
  { key: "projects", href: ROUTES.projects, icon: FolderOpen },
  { key: "templates", href: ROUTES.templates, icon: LayoutTemplate },
  { key: "demo", href: ROUTES.workspaceDemo, icon: MonitorPlay },
] as const;
