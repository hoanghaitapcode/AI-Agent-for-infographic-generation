import type { DocumentSpec } from "../editor/types";

export interface VersionSummary {
  revision: number;
  createdAt: string;
}

export interface VersionListResponse {
  items: VersionSummary[];
  limit: number;
  offset: number;
}

export interface VersionPaginationOptions {
  limit?: number;
  offset?: number;
}

export interface VersionAPI {
  list(
    projectId: string,
    options?: VersionPaginationOptions,
    signal?: AbortSignal
  ): Promise<VersionListResponse>;
  get(
    projectId: string,
    revision: number,
    signal?: AbortSignal
  ): Promise<DocumentSpec>;
  restore(
    projectId: string,
    sourceRevision: number,
    baseRevision: number,
    signal?: AbortSignal
  ): Promise<DocumentSpec>;
}
