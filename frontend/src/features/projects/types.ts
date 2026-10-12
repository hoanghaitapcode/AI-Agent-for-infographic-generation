import type { DocumentSpec } from "../editor/types";

export interface Project {
  id: string;
  name: string;
  createdAt: string;
  updatedAt: string;
}

export interface ProjectListResponse {
  items: Project[];
  limit: number;
  offset: number;
}

export interface CreateProjectResponse {
  project: Project;
  document: DocumentSpec;
}

export interface CreateProjectInput {
  name: string;
}

export interface ProjectPaginationOptions {
  limit?: number;
  offset?: number;
}
