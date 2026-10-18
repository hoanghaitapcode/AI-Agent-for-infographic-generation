import type { Project, ProjectFilter, ProjectSort } from "./types";
import { RECENT_WINDOW_MS } from "./constants";
import { appTimeZone } from "@/i18n/config";

const normalize = (value: string) => value.toLocaleLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "").replace(/đ/g, "d");

export function selectProjects(projects: Project[], query: string, filter: ProjectFilter, sort: ProjectSort, locale: string) {
  const search = normalize(query.trim());
  const cutoff = Date.now() - RECENT_WINDOW_MS;
  return projects.filter(project => (!search || normalize(project.name).includes(search)) && (filter !== "recent" || Date.parse(project.updatedAt) >= cutoff))
    .sort((a, b) => sort === "name" ? a.name.localeCompare(b.name, locale) : (Date.parse(b.updatedAt) || 0) - (Date.parse(a.updatedAt) || 0));
}

export function formatDateTime(isoString: string, locale = "vi"): string {
  const date = new Date(isoString);
  if (!Number.isFinite(date.getTime())) return isoString;
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", timeZone: appTimeZone,
  }).format(date);
}
