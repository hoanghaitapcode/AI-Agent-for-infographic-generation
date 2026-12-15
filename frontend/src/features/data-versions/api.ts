import { APIError, createJsonRequest, readJsonObject } from "@/lib/api/client";
import type { TransportOptions } from "@/lib/api/transport";
import { sessionIdentity } from "../auth/session-identity";
import { readDocument } from "../editor/api/documents";
import type { VersionAPI, VersionSummary } from "./types";

export class VersionAPIError extends APIError {
  constructor(status: number, code: string, message: string, currentRevision?: number) {
    super(status, code, message, { currentRevision });
    this.name = "VersionAPIError";
  }
}

const errorMessages: Record<string, string> = {
  unauthenticated: "Your session is no longer valid. Please sign in again.",
  not_found: "Project or version not found, or you do not have access.",
  invalid_request: "Invalid request. Revisions must be positive integers.",
  revision_conflict: "The version changed on the server. Refresh the list before restoring.",
  invalid_document: "Cannot restore: some attributes on the current draft are locked.",
  request_failed: "Could not load version history. Please try again later.",
};

function readVersionSummary(value: unknown): VersionSummary {
  const { revision, createdAt } = readJsonObject(value);
  if (typeof revision !== "number" || !Number.isInteger(revision) || revision < 1 || typeof createdAt !== "string") {
    throw new TypeError("Invalid version payload from the server.");
  }
  return { revision, createdAt };
}

const projectPath = (projectId: string) => `/api/v1/projects/${encodeURIComponent(projectId)}`;

export function createVersionAPI(fetchImpl?: typeof fetch): VersionAPI {
  const request = createJsonRequest(fetchImpl);
  async function send<T>(path: string, options: TransportOptions, decode: (body: unknown) => T): Promise<T> {
    const epoch = sessionIdentity.getSnapshot().epoch;
    try {
      return await request(path, options, decode);
    } catch (error) {
      options.signal?.throwIfAborted();
      if (!(error instanceof APIError)) throw error;
      if (error.status === 401) sessionIdentity.end(epoch);
      throw new VersionAPIError(error.status, error.code,
        error.httpMessage ?? errorMessages[error.code] ?? errorMessages.request_failed, error.currentRevision);
    }
  }

  return {
    list(projectId, { limit = 20, offset = 0 } = {}, signal) {
      const params = new URLSearchParams({ limit: String(limit), offset: String(offset) });
      return send(`${projectPath(projectId)}/versions?${params}`, { signal }, value => {
        const body = readJsonObject(value);
        if (!Array.isArray(body.items)) throw new TypeError("Invalid version list payload from the server.");
        return {
          items: body.items.map(readVersionSummary),
          limit: typeof body.limit === "number" ? body.limit : limit,
          offset: typeof body.offset === "number" ? body.offset : offset,
        };
      });
    },
    get(projectId, revision, signal) {
      return send(`${projectPath(projectId)}/versions/${encodeURIComponent(revision)}`, { signal }, readDocument);
    },
    async restore(projectId, sourceRevision, baseRevision, signal) {
      if (!Number.isInteger(sourceRevision) || sourceRevision < 1 || !Number.isInteger(baseRevision) || baseRevision < 1) {
        throw new VersionAPIError(400, "invalid_request", errorMessages.invalid_request);
      }
      return send(`${projectPath(projectId)}/restore`, { method: "POST", body: { sourceRevision, baseRevision }, signal }, readDocument);
    },
  };
}

export const versionAPI = createVersionAPI();
