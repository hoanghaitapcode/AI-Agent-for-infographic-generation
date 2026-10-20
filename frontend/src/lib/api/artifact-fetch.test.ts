import { describe, expect, it, vi } from "vitest";
import { createArtifactFetch } from "./artifact-fetch";

describe("createArtifactFetch", () => {
  const prefix = "/api/v1/projects/project-a/";
  const scopedPrefix = `${prefix}artifacts/artifact-a/`;
  const endpoints = [
    "document",
    "edit-proposals",
    "edit-operations",
    "versions",
    "restore",
    "images/generate",
    "images/enhance-prompt",
  ];

  it.each(endpoints)("scopes the same-project %s endpoint and its query/child paths", async (endpoint) => {
    const response = new Response("{}");
    const request = vi.fn<typeof fetch>().mockResolvedValue(response);
    const client = createArtifactFetch("project-a", "artifact-a", request);

    for (const suffix of [endpoint, `${endpoint}?limit=5&cursor=next`, `${endpoint}/item-id`]) {
      expect(await client(prefix + suffix)).toBe(response);
      expect(request).toHaveBeenLastCalledWith(scopedPrefix + suffix, undefined);
    }
    expect(request).toHaveBeenCalledTimes(3);
  });

  it.each([
    "/api/v1/assets/asset-a",
    "/api/v1/assets/upload",
    `${prefix}assets`,
    `${prefix}assets/upload`,
    `${prefix}upload`,
    "/api/v1/projects/project-b/document",
    "/api/v1/projects/project-a-other/document",
    "/api/v1/jobs/job-a",
    `${scopedPrefix}document`,
    ...endpoints.map((endpoint) => `${prefix}${endpoint}-unrelated`),
  ])("leaves unrelated URL %s unchanged", async (url) => {
    const request = vi.fn<typeof fetch>().mockResolvedValue(new Response("{}"));
    const client = createArtifactFetch("project-a", "artifact-a", request);
    const init: RequestInit = { method: "POST", body: "payload", signal: new AbortController().signal };

    await client(url, init);

    expect(request).toHaveBeenCalledExactlyOnceWith(url, init);
    expect(request.mock.calls[0][1]).toBe(init);
  });

  it.each([
    ["document", "PUT"],
    ["edit-operations", "POST"],
    ["images/generate", "POST"],
    ["images/enhance-prompt", "POST"],
  ])("preserves method, body, headers and signal for %s", async (endpoint, method) => {
    const request = vi.fn<typeof fetch>().mockResolvedValue(new Response("{}"));
    const client = createArtifactFetch("project-a", "artifact-a", request);
    const signal = new AbortController().signal;
    const body = JSON.stringify({ targetId: "image-target", baseRevision: 7 });
    const init: RequestInit = { method, body, signal, headers: { "Content-Type": "application/json" } };

    await client(prefix + endpoint, init);

    expect(request).toHaveBeenCalledExactlyOnceWith(scopedPrefix + endpoint, init);
    const forwarded = request.mock.calls[0][1]!;
    expect(forwarded).toBe(init);
    expect(forwarded.method).toBe(method);
    expect(forwarded.body).toBe(body);
    expect(forwarded.signal).toBe(signal);
    expect(forwarded.headers).toBe(init.headers);
  });

  it("encodes project and artifact IDs in the rewritten URL", async () => {
    const request = vi.fn<typeof fetch>().mockResolvedValue(new Response("{}"));
    const client = createArtifactFetch("project /one", "artifact /two", request);

    await client("/api/v1/projects/project%20%2Fone/document?revision=7");

    expect(request).toHaveBeenCalledExactlyOnceWith(
      "/api/v1/projects/project%20%2Fone/artifacts/artifact%20%2Ftwo/document?revision=7",
      undefined,
    );
  });

  it("passes unrelated URL and Request objects through with their identity and options", async () => {
    const request = vi.fn<typeof fetch>().mockResolvedValue(new Response("{}"));
    const client = createArtifactFetch("project-a", "artifact-a", request);
    const init: RequestInit = { signal: new AbortController().signal };
    const url = new URL("https://example.test/api/v1/projects/project-b/document");
    const original = new Request("https://example.test/api/v1/assets/upload", { method: "POST", body: "image bytes" });

    for (const input of [url, original]) {
      await client(input, init);
      expect(request.mock.calls.at(-1)?.[0]).toBe(input);
      expect(request.mock.calls.at(-1)?.[1]).toBe(init);
    }
    expect(original.method).toBe("POST");
    expect(await original.text()).toBe("image bytes");
  });
});
