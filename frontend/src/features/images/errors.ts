export function imageErrorKey(error: unknown) {
  const value = error && typeof error === "object" ? error : {};
  const status = "status" in value ? value.status : undefined;
  const code = "code" in value ? value.code : undefined;
  if (status === 401) return "session";
  if (status === 409) return "conflict";
  if (status === 422 || status === 400 || status === 413 || status === 415) return "invalid";
  if (code === "timeout") return "timeout";
  return "requestFailed";
}
