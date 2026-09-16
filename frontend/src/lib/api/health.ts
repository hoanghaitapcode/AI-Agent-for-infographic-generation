export type Health = { status: "ok"; service: string };

export async function getHealth(signal?: AbortSignal): Promise<Health> {
  const response = await fetch("/api/healthz", { cache: "no-store", signal });
  if (!response.ok) throw new Error("Backend chưa sẵn sàng. Hãy chạy npm run api:dev.");
  const body = await response.json();
  if (body.status !== "ok" || typeof body.service !== "string") throw new Error("API trả về dữ liệu không hợp lệ.");
  return body as Health;
}
