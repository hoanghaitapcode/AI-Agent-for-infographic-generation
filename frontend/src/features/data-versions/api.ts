import type { DocumentSpec } from "../editor/types";
import { sessionIdentity } from "../auth/session-identity";
import type {
  VersionAPI,
  VersionListResponse,
  VersionPaginationOptions,
  VersionSummary,
} from "./types";

export class VersionAPIError extends Error {
  readonly status: number;
  readonly code: string;
  readonly currentRevision?: number;

  constructor(
    status: number,
    code: string,
    message: string,
    currentRevision?: number
  ) {
    super(message);
    this.name = "VersionAPIError";
    this.status = status;
    this.code = code;
    this.currentRevision = currentRevision;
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

const record = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

function validateVersionSummary(item: unknown): VersionSummary {
  if (
    !record(item) ||
    typeof item.revision !== "number" ||
    !Number.isInteger(item.revision) ||
    item.revision < 1 ||
    typeof item.createdAt !== "string"
  ) {
    throw new VersionAPIError(
      0,
      "invalid_response",
      "Invalid version payload from the server."
    );
  }
  return {
    revision: item.revision,
    createdAt: item.createdAt,
  };
}

function validateDocumentSpec(value: unknown): DocumentSpec {
  if (
    !record(value) ||
    value.schemaVersion !== 1 ||
    typeof value.documentId !== "string" ||
    !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(
      value.documentId
    ) ||
    !Number.isInteger(value.revision) ||
    (value.revision as number) < 1 ||
    !record(value.canvas) ||
    !record(value.theme) ||
    !Array.isArray(value.elements)
  ) {
    throw new VersionAPIError(
      0,
      "invalid_response",
      "Invalid document snapshot payload from the server."
    );
  }
  return value as DocumentSpec;
}

export function createVersionAPI(
  request: typeof fetch = (...args) => fetch(...args)
): VersionAPI {
  const sessionRequest: typeof fetch = async (input, init) => {
    const epoch = sessionIdentity.getSnapshot().epoch;
    const response = await request(input, init);
    init?.signal?.throwIfAborted();
    if (response.status === 401) sessionIdentity.end(epoch);
    return response;
  };
  return {
    async list(
      projectId: string,
      options: VersionPaginationOptions = {},
      signal?: AbortSignal
    ): Promise<VersionListResponse> {
      const limit = options.limit ?? 20;
      const offset = options.offset ?? 0;
      const params = new URLSearchParams({
        limit: String(limit),
        offset: String(offset),
      });

      const url = `/api/v1/projects/${encodeURIComponent(
        projectId
      )}/versions?${params.toString()}`;

      const response = await sessionRequest(url, {
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
        signal,
      });

      const body: unknown = await response.json().catch(() => null);

      if (!response.ok) {
        const error = record(body) && record(body.error) ? body.error : {};
        const code =
          typeof error.code === "string" ? error.code : "request_failed";
        const message =
          typeof error.message === "string" && error.message
            ? error.message
            : errorMessages[code] ?? errorMessages.request_failed;
        throw new VersionAPIError(response.status, code, message);
      }

      if (!record(body) || !Array.isArray(body.items)) {
        throw new VersionAPIError(
          0,
          "invalid_response",
          "Invalid version list payload from the server."
        );
      }

      const items = body.items.map(validateVersionSummary);
      return {
        items,
        limit: typeof body.limit === "number" ? body.limit : limit,
        offset: typeof body.offset === "number" ? body.offset : offset,
      };
    },

    async get(
      projectId: string,
      revision: number,
      signal?: AbortSignal
    ): Promise<DocumentSpec> {
      const url = `/api/v1/projects/${encodeURIComponent(
        projectId
      )}/versions/${encodeURIComponent(revision)}`;

      const response = await sessionRequest(url, {
        method: "GET",
        credentials: "same-origin",
        cache: "no-store",
        signal,
      });

      const body: unknown = await response.json().catch(() => null);

      if (!response.ok) {
        const error = record(body) && record(body.error) ? body.error : {};
        const code =
          typeof error.code === "string" ? error.code : "request_failed";
        const message =
          typeof error.message === "string" && error.message
            ? error.message
            : errorMessages[code] ?? errorMessages.request_failed;
        throw new VersionAPIError(response.status, code, message);
      }

      return validateDocumentSpec(body);
    },

    async restore(
      projectId: string,
      sourceRevision: number,
      baseRevision: number,
      signal?: AbortSignal
    ): Promise<DocumentSpec> {
      if (
        !Number.isInteger(sourceRevision) ||
        sourceRevision < 1 ||
        !Number.isInteger(baseRevision) ||
        baseRevision < 1
      ) {
        throw new VersionAPIError(
          400,
          "invalid_request",
          "Invalid request. Revisions must be positive integers."
        );
      }

      const url = `/api/v1/projects/${encodeURIComponent(projectId)}/restore`;

      const response = await sessionRequest(url, {
        method: "POST",
        headers: {
          "Content-Type": "application/json",
        },
        credentials: "same-origin",
        cache: "no-store",
        body: JSON.stringify({
          sourceRevision,
          baseRevision,
        }),
        signal,
      });

      const body: unknown = await response.json().catch(() => null);

      if (!response.ok) {
        const error = record(body) && record(body.error) ? body.error : {};
        const code =
          typeof error.code === "string" ? error.code : "request_failed";
        const currentRevision =
          typeof error.currentRevision === "number"
            ? error.currentRevision
            : undefined;

        let message =
          typeof error.message === "string" && error.message
            ? error.message
            : errorMessages[code] ?? errorMessages.request_failed;

        if (response.status === 422 && !error.message) {
          message = "Cannot restore: some attributes on the current draft are locked.";
        } else if (response.status === 409 && !error.message) {
          message = `Version conflict: the server already has a newer version${
            currentRevision ? ` (r${currentRevision})` : ""
          }. Refresh the list.`;
        }

        throw new VersionAPIError(
          response.status,
          code,
          message,
          currentRevision
        );
      }

      return validateDocumentSpec(body);
    },
  };
}

export const versionAPI = createVersionAPI();
