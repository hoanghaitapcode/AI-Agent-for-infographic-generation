import { apiClient } from "@/lib/api/client";
import type {
  Project,
  ProjectListResponse,
  CreateProjectResponse,
  ProjectPaginationOptions,
  ProjectResponse,
} from "./types";
import { PROJECT_API_DEFAULT_PAGE_SIZE } from "./constants";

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

  return apiClient<ProjectListResponse>(`/api/v1/projects?${params.toString()}`, {
    method: "GET",
    cache: "no-store",
    signal,
  });
}

export async function getProject(id: string, signal?: AbortSignal): Promise<Project> {
  const data = await apiClient<ProjectResponse>(
    `/api/v1/projects/${encodeURIComponent(id)}`,
    {
      method: "GET",
      cache: "no-store",
      signal,
    }
  );
  return data.project;
}

export async function createProject(
  name: string,
  signal?: AbortSignal
): Promise<CreateProjectResponse> {
  return apiClient<CreateProjectResponse>("/api/v1/projects", {
    method: "POST",
    body: JSON.stringify({ name }),
    signal,
  });
}

export async function deleteProject(id: string, signal?: AbortSignal): Promise<void> {
  await apiClient<void>(`/api/v1/projects/${encodeURIComponent(id)}`, {
    method: "DELETE",
    signal,
  });
}
