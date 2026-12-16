import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createImageGenerationWorkflow, type ImageWorkflowState } from "./workflow";
import type { JobResponse, JobStatusResponse } from "./api";

const uuid = "11111111-1111-4111-8111-111111111111";
const assetUuid = "22222222-2222-4222-8222-222222222222";

function queued(jobId = uuid, key = "33333333-3333-4333-8333-333333333333"): JobResponse {
  return { jobId, status: "queued", projectId: "p1", targetId: "img-1", baseRevision: 3, idempotencyKey: key };
}

function running(): JobStatusResponse {
  return { ...queued(), status: "running", createdAt: "2026-01-01T00:00:00Z", updatedAt: "2026-01-01T00:00:00Z" };
}

function ready(): JobStatusResponse {
  return { ...running(), status: "succeeded", resultAssetId: assetUuid };
}

async function waitForState(workflow: ReturnType<typeof createImageGenerationWorkflow>, pred: (s: ImageWorkflowState) => boolean, steps = 20) {
  for (let i = 0; i < steps; i++) {
    if (pred(workflow.getState())) return workflow.getState();
    await Promise.resolve();
    await Promise.resolve();
    await Promise.resolve();
  }
  return workflow.getState();
}

describe("ImageGenerationWorkflow", () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: [] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("start freezes the attempt and polls until ready (R13-T05)", async () => {
    const generate = vi.fn(async (_projectId: string, req: { idempotencyKey?: string }) =>
      queued(uuid, req.idempotencyKey ?? "33333333-3333-4333-8333-333333333333"));
    const getJobStatus = vi.fn(async (jobId: string) => ({ ...running(), jobId }));
    const workflow = createImageGenerationWorkflow({
      api: { generateImage: generate, getJobStatus },
      commit: { apply: vi.fn(async () => ({ success: true as const, assetId: assetUuid })) },
    });
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 3, sessionEpoch: 1 });

    void workflow.start({ prompt: "  a mountain  " });
    await waitForState(workflow, s => s.phase === "polling");
    expect(workflow.getState().attempt).toMatchObject({
      projectId: "p1", targetId: "img-1", baseRevision: 3, prompt: "a mountain", jobId: uuid,
    });
    expect(Object.isFrozen(workflow.getState().attempt)).toBe(true);
    expect(generate).toHaveBeenCalledTimes(1);
    expect(generate.mock.calls[0]![1]).toMatchObject({ prompt: "a mountain" });

    const key = workflow.getState().attempt?.idempotencyKey ?? "33333333-3333-4333-8333-333333333333";
    getJobStatus.mockResolvedValue({ ...ready(), idempotencyKey: key });
    await workflow.check();
    await waitForState(workflow, s => s.phase === "ready");
    expect(workflow.getState().job?.resultAssetId).toBe(assetUuid);
  });

  it("uncertain submit keeps the frozen key for recover; definitive 409 clears it", async () => {
    const generate = vi.fn()
      .mockRejectedValueOnce(Object.assign(new Error("network"), { kind: "network" }))
      .mockImplementationOnce(async (_projectId: string, req: { idempotencyKey?: string }) =>
        queued(uuid, req.idempotencyKey ?? "33333333-3333-4333-8333-333333333333"));
    const workflow = createImageGenerationWorkflow({
      api: { generateImage: generate, getJobStatus: async (jobId) => ({ ...running(), jobId }) },
      commit: { apply: async () => ({ success: true, assetId: assetUuid }) },
    });
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 3, sessionEpoch: 1 });

    void workflow.start({ prompt: "mountain" });
    await waitForState(workflow, s => s.phase === "idle" && s.error?.kind === "submit");
    const firstKey = workflow.getState().attempt?.idempotencyKey;
    expect(firstKey).toBeTruthy();

    workflow.recover(workflow.getState().attempt!);
    await waitForState(workflow, s => s.phase === "polling");
    expect(generate).toHaveBeenCalledTimes(2);
    expect(generate.mock.calls[1]![1]).toMatchObject({ idempotencyKey: firstKey });

    workflow.clearAttempt();
    generate.mockRejectedValueOnce({ status: 409, code: "revision_conflict", message: "conflict" });
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 4, sessionEpoch: 1 });
    void workflow.start({ prompt: "mountain" });
    await waitForState(workflow, s => s.error?.kind === "submit" && s.error.status === 409);
    expect(workflow.getState().attempt).toBeNull();
  });

  it("replays the original billing and design context after a lost response", async () => {
    const generate = vi.fn()
      .mockRejectedValueOnce(Object.assign(new Error("lost response"), { kind: "network" }))
      .mockRejectedValueOnce({ status: 404, code: "image_credential_not_found" });
    const workflow = createImageGenerationWorkflow({
      api: { generateImage: generate, getJobStatus: vi.fn() },
      commit: { apply: async () => ({ success: true, assetId: assetUuid }) },
    });
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 3, sessionEpoch: 1 });
    const source = { source: "user" as const, provider: "openai" as const, credentialId: "old-key" };
    const context = { analysisId: uuid, locale: "vi" } as const;
    await workflow.start({ prompt: "mountain", imageBilling: source, ...context });
    source.credentialId = "new-key";
    expect(Object.isFrozen(workflow.getState().attempt?.imageBilling)).toBe(true);

    await workflow.start({ prompt: "new input", locale: "en", imageBilling: { source: "platform" } });
    expect(generate).toHaveBeenCalledTimes(2);
    expect(generate.mock.calls[0]?.[1]).toMatchObject(context);
    expect(generate.mock.calls[0]?.[1].imageBilling).toEqual({ ...source, credentialId: "old-key" });
    expect(generate.mock.calls[1]?.[1]).toEqual(generate.mock.calls[0]?.[1]);
    expect(workflow.getState().attempt).toBeNull();
  });

  it("scope change fences late poll results (R13-T06)", async () => {
    let resolveStatus: (job: JobStatusResponse) => void = () => {};
    const workflow = createImageGenerationWorkflow({
      api: {
        generateImage: async (_p, req) => queued(uuid, req.idempotencyKey ?? "33333333-3333-4333-8333-333333333333"),
        getJobStatus: () => new Promise<JobStatusResponse>(resolve => { resolveStatus = resolve; }),
      },
      commit: { apply: async () => ({ success: true, assetId: assetUuid }) },
    });
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 3, sessionEpoch: 1 });
    void workflow.start({ prompt: "mountain" });
    await waitForState(workflow, s => s.phase === "polling");

    workflow.setScope({ projectId: "p1", targetId: "img-2", baseRevision: 5, sessionEpoch: 1 });
    resolveStatus(ready());
    await waitForState(workflow, s => s.attempt === null && s.job === null, 30);
    expect(workflow.getState().job).toBeNull();
    expect(workflow.getState().attempt).toBeNull();
  });

  it("apply commits through the adapter and surfaces conflicts without bypassing persistence", async () => {
    const apply = vi.fn(async () => ({ success: false as const, reason: "revision_changed" as const, status: 409 }));
    const workflow = createImageGenerationWorkflow({
      api: {
        generateImage: async (_p, req) => ({
          ...queued(uuid, req.idempotencyKey ?? "33333333-3333-4333-8333-333333333333"),
          status: "succeeded",
          resultAssetId: assetUuid,
        }),
        getJobStatus: async () => ready(),
      },
      commit: { apply },
    });
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 3, sessionEpoch: 1 });
    void workflow.start({ prompt: "mountain" });
    await waitForState(workflow, s => s.phase === "ready");

    const outcome = await workflow.apply();
    expect(outcome).toMatchObject({ success: false, reason: "revision_changed" });
    expect(apply).toHaveBeenCalledWith(expect.objectContaining({ assetId: assetUuid, targetId: "img-1" }));
    expect(workflow.getState().error).toMatchObject({ kind: "apply", code: "revision_changed", status: 409 });
  });

  it("does not auto-retry mutations on network failure", async () => {
    const generate = vi.fn(async () => { throw Object.assign(new Error("down"), { kind: "network" }); });
    const workflow = createImageGenerationWorkflow({
      api: { generateImage: generate, getJobStatus: async () => running() },
      commit: { apply: async () => ({ success: true, assetId: assetUuid }) },
    });
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 3, sessionEpoch: 1 });
    await workflow.start({ prompt: "mountain" });
    expect(generate).toHaveBeenCalledTimes(1);
  });

  it("dispose releases pending work and stops listeners", async () => {
    const workflow = createImageGenerationWorkflow({
      api: {
        generateImage: () => new Promise(() => {}),
        getJobStatus: async () => running(),
      },
      commit: { apply: async () => ({ success: true, assetId: assetUuid }) },
    });
    const listener = vi.fn();
    workflow.subscribe(listener);
    workflow.setScope({ projectId: "p1", targetId: "img-1", baseRevision: 3, sessionEpoch: 1 });
    void workflow.start({ prompt: "mountain" });
    workflow.dispose();
    expect(listener).toHaveBeenCalled();
    await expect(workflow.start({ prompt: "again" })).resolves.toBeUndefined();
  });
});
