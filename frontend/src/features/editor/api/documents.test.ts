import { expect, it, vi } from "vitest";
import { createDocumentAPI } from "./documents";
import { fixture } from "../tests/fixture";

it("uses the shared transport with relative URL, credentials and baseRevision", async () => {
  const request = vi.fn<typeof fetch>().mockResolvedValue(new Response(JSON.stringify({ ...fixture(), revision: 2 }), { status: 200 }));
  const api = createDocumentAPI(request);
  const signal = new AbortController().signal;
  await api.save("project/id", fixture(), signal);
  const [url, options] = request.mock.calls[0];
  expect(url).toBe("/api/v1/projects/project%2Fid/document");
  expect(options).toMatchObject({ method: "PUT", credentials: "same-origin", cache: "no-store", signal });
  expect(JSON.parse(options?.body as string)).toEqual({ baseRevision: 1, spec: fixture() });
});

it("parses conflict revision and keeps backend error codes", async () => {
  const request = vi.fn<typeof fetch>().mockResolvedValue(new Response(JSON.stringify({ error: { code: "revision_conflict", currentRevision: 9 } }), { status: 409 }));
  await expect(createDocumentAPI(request).save("p", fixture(), new AbortController().signal))
    .rejects.toMatchObject({ status: 409, code: "revision_conflict", currentRevision: 9 });
});

it.each(["not json", JSON.stringify({}), JSON.stringify({ ...fixture(), revision: 0 })])("rejects malformed success data", async (body) => {
  const request = vi.fn<typeof fetch>().mockResolvedValue(new Response(body));
  await expect(createDocumentAPI(request).load("p", new AbortController().signal)).rejects.toMatchObject({ code: "invalid_response" });
});

it("handles non-JSON proxy errors without displaying arbitrary response HTML", async () => {
  const request = vi.fn<typeof fetch>().mockResolvedValue(new Response("<h1>proxy error</h1>", { status: 502 }));
  await expect(createDocumentAPI(request).load("p", new AbortController().signal)).rejects.toMatchObject({ status: 502, code: "request_failed" });
});
