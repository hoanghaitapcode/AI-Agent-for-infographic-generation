export type Health = { status: "ok"; service: string };
export type Readiness = {
  status: "ready" | "unavailable";
  service: string;
  database: "connected" | "disconnected" | "unhealthy";
  error?: string;
};

export async function getHealth(signal?: AbortSignal): Promise<Health> {
  const response = await fetch("/api/healthz", { cache: "no-store", signal });
  if (!response.ok) throw new Error("Backend chưa sẵn sàng. Hãy chạy npm run api:dev.");
  const body = await response.json();
  if (body.status !== "ok" || typeof body.service !== "string") throw new Error("API trả về dữ liệu không hợp lệ.");
  return body as Health;
}

export async function getReadiness(signal?: AbortSignal): Promise<Readiness> {
  const response = await fetch("/api/readyz", { cache: "no-store", signal });
  const body = await response.json();
  if (!response.ok) {
    throw new Error(body.error || "Cơ sở dữ liệu chưa sẵn sàng.");
  }
  return body as Readiness;
}

