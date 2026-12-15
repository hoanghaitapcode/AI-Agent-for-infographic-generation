import { expect, it, vi } from "vitest";
import { createEditAPI } from "./edits";

const input = { baseRevision: 1, targetId: "title-01", instruction: "Edit" };
const valid = { ...input, operations: [{ type: "replace_text", targetId: "title-01", text: "New" }],
  diff: { targetId: "title-01", field: "text", before: "Old", after: "New" }, providerSource: "mock" };

it("rejects mismatched scope, revision and diff from a provider response", async () => {
  for (const bad of [{ ...valid, targetId: "other" }, { ...valid, baseRevision: 2 }, { ...valid, diff: { ...valid.diff, after: "different" } }, { ...valid, operations: [] }]) {
    const api = createEditAPI(vi.fn(async () => Response.json(bad)));
    await expect(api.propose("a", input, new AbortController().signal)).rejects.toMatchObject({ code: "invalid_response" });
  }
});

it("forwards only the proposal request with cancellation and surfaces provider-unavailable", async () => {
  const request = vi.fn<typeof fetch>(async () => Response.json({ error: { code: "provider_unavailable" } }, { status: 503 }));
  const api = createEditAPI(request);
  const signal = new AbortController().signal;
  await expect(api.propose("a/b", input, signal)).rejects.toMatchObject({ status: 503, code: "provider_unavailable" });
  expect(request.mock.calls[0][0]).toBe("/api/v1/projects/a%2Fb/edit-proposals");
  expect(request.mock.calls[0][1]?.signal).toBeInstanceOf(AbortSignal);
  expect(JSON.parse(request.mock.calls[0][1]?.body as string)).toEqual(input);
});
