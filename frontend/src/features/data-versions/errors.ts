export type VersionErrorKind =
  | "session"
  | "locked"
  | "revisionConflict"
  | "network"
  | "loadFailed"
  | "exportFailed"
  | "unknown";

/** Map a domain error (or bare code) to a stable key under `versionHistory.errors.*`. Never use raw server text. */
export function versionErrorKind(input: unknown): VersionErrorKind {
  const value = input && typeof input === "object" ? input : {};
  const status = "status" in value ? value.status : undefined;
  const code = typeof input === "string" ? input : "code" in value ? value.code : undefined;

  if (status === 401 || code === "unauthenticated") return "session";
  if (status === 409 || code === "revision_conflict") return "revisionConflict";
  if (status === 422 || code === "invalid_document") return "locked";
  if (
    code === "network_error" ||
    code === "timeout" ||
    (value as Error).name === "TypeError"
  ) {
    return "network";
  }
  if (
    code === "dirty_draft" ||
    code === "canvas_error" ||
    code === "asset_load_failed"
  ) {
    return "exportFailed";
  }
  if (
    code === "not_found" ||
    code === "invalid_request" ||
    code === "invalid_response" ||
    code === "request_failed" ||
    code === "dependency_unavailable" ||
    code === "failed"
  ) {
    return "loadFailed";
  }
  return "unknown";
}

/** True when a restore-error kind has a recovery guidance block. */
export function hasRestoreGuidance(kind: VersionErrorKind): boolean {
  return (
    kind === "locked" ||
    kind === "revisionConflict" ||
    kind === "session" ||
    kind === "network"
  );
}
