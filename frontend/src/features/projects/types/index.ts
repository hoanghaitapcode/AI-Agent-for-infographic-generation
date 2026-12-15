import type { DocumentSpec } from "../../editor/types";

export interface Project {
  id: string;
  name: string;
  createdAt: string;
  updatedAt: string;
}
export interface ProjectListResponse { items: Project[]; limit: number; offset: number }
export interface ProjectResponse { project: Project }
export type ProjectPreview = { kind: "image"; assetId: string } | { kind: "document"; spec: DocumentSpec } | { kind: "empty" };
export interface CreateProjectResponse extends ProjectResponse { document: DocumentSpec }
export interface CreateProjectInput { name: string }
export interface ProjectPaginationOptions { limit?: number; offset?: number }
export type ProjectFilter = "all" | "recent";
export type ProjectSort = "updated" | "name";
export interface ProjectCardProps { project: Project; onDelete: (id: string) => Promise<void> }
export interface CreateProjectModalProps { isOpen: boolean; onClose: () => void; onCreated?: () => void }
