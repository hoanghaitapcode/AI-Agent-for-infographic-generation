import { readJsonObject, requestJson } from "@/lib/api/client";
import { readDocument } from "@/features/editor/api/documents";
import type {
  Project,
  ProjectListResponse,
  ProjectPreview,
  CreateProjectResponse,
  ProjectPaginationOptions,
} from "./types";
import { PROJECT_API_DEFAULT_PAGE_SIZE } from "./constants";

const projectsPath = "/api/v1/projects";

function readProject(value: unknown): Project {
  const { id, name, createdAt, updatedAt } = readJsonObject(value);
  if (typeof id !== "string" || !id || typeof name !== "string" ||
      typeof createdAt !== "string" || typeof updatedAt !== "string") {
    throw new TypeError("Unexpected project response.");
  }
  return { id, name, createdAt, updatedAt };
}

export async function listProjects(
  options: ProjectPaginationOptions = {},
  signal?: AbortSignal
): Promise<ProjectListResponse> {
  const limit = options.limit ?? PROJECT_API_DEFAULT_PAGE_SIZE;
  const offset = options.offset ?? 0;
  const params = new URLSearchParams({
    limit: String(limit),
    offset: String(offset),
  });

  return requestJson(`${projectsPath}?${params}`, { signal }, value => {
    const { items, limit, offset } = readJsonObject(value);
    if (!Array.isArray(items) || typeof limit !== "number" || !Number.isInteger(limit) ||
        typeof offset !== "number" || !Number.isInteger(offset)) {
      throw new TypeError("Unexpected project collection response.");
    }
    return { items: items.map(readProject), limit, offset };
  });
}

export async function getProject(id: string, signal?: AbortSignal): Promise<Project> {
  return requestJson(`${projectsPath}/${encodeURIComponent(id)}`, { signal },
    value => readProject(readJsonObject(value).project));
}

export function getProjectPreview(id: string, signal: AbortSignal): Promise<ProjectPreview> {
  return requestJson(`${projectsPath}/${encodeURIComponent(id)}/preview`, { signal, timeoutMs: 10_000 }, value => {
    const preview = readJsonObject(value);
    switch (preview.kind) {
      case "empty": return { kind: "empty" };
      case "document": return { kind: "document", spec: readDocument(preview.spec) };
      case "image":
        if (typeof preview.assetId === "string" && preview.assetId) return { kind: "image", assetId: preview.assetId };
    }
    throw new TypeError("Unexpected project preview response.");
  });
}

export async function createProject(
  name: string,
  signal?: AbortSignal
): Promise<CreateProjectResponse> {
  return requestJson(projectsPath, { method: "POST", body: { name }, signal }, value => {
    const { project, document } = readJsonObject(value);
    return { project: readProject(project), document: readDocument(document) };
  });
}

export async function deleteProject(id: string, signal?: AbortSignal): Promise<void> {
  return requestJson(`${projectsPath}/${encodeURIComponent(id)}`, { method: "DELETE", signal }, () => undefined);
}
