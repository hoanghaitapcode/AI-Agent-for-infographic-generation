"use client";

import { useEffect, useMemo, useSyncExternalStore } from "react";
import {
  createImageGenerationWorkflow,
  type FrozenAttempt,
  type ImageGenerationWorkflow,
  type ImageWorkflowCommitAdapter,
  type ImageWorkflowScope,
  type ImageWorkflowState,
} from "./workflow";
import { imageAPI } from "./api";

export type UseImageWorkflowOptions = {
  api?: Pick<typeof imageAPI, "generateImage" | "getJobStatus">;
  commit: ImageWorkflowCommitAdapter;
  scope: ImageWorkflowScope | null;
};

const emptyState: ImageWorkflowState = {
  phase: "idle",
  attempt: null,
  job: null,
  error: null,
  appliedJobId: null,
  appliedAssetId: null,
  sessionEpoch: null,
};

function scopeKey(scope: ImageWorkflowScope | null) {
  if (!scope) return "";
  return `${scope.projectId}|${scope.artifactId ?? ""}|${scope.targetId}|${scope.baseRevision}|${scope.sessionEpoch}`;
}

/**
 * React bridge for the shared image generation workflow.
 * UI only renders state and calls actions — sequencing lives in the workflow.
 */
export function useImageWorkflow(options: UseImageWorkflowOptions): {
  workflow: ImageGenerationWorkflow;
  state: ImageWorkflowState;
} {
  const { api, commit, scope } = options;

  // Stable store instance; collaborators are pushed in an effect.
  const workflow = useMemo(() => createImageGenerationWorkflow({
    api: {
      generateImage: (projectId, req, signal) =>
        (api ?? imageAPI).generateImage(projectId, req, signal),
      getJobStatus: (jobId, signal) =>
        (api ?? imageAPI).getJobStatus(jobId, signal),
    },
    commit,
  // eslint-disable-next-line react-hooks/exhaustive-deps -- configure() below keeps collaborators current
  }), []);

  useEffect(() => {
    workflow.configure({
      api: {
        generateImage: (projectId, req, signal) =>
          (api ?? imageAPI).generateImage(projectId, req, signal),
        getJobStatus: (jobId, signal) =>
          (api ?? imageAPI).getJobStatus(jobId, signal),
      },
      commit,
    });
  }, [workflow, api, commit]);

  // Abort pending work on unmount; keep the instance so StrictMode remount can reuse it.
  useEffect(() => () => { workflow.cancelPending(); }, [workflow]);

  const key = scopeKey(scope);
  useEffect(() => {
    workflow.setScope(scope);
  }, [workflow, key]); // eslint-disable-line react-hooks/exhaustive-deps -- key captures scope identity

  const state = useSyncExternalStore(
    listener => workflow.subscribe(() => listener()),
    () => workflow.getState() ?? emptyState,
    () => emptyState,
  );

  return { workflow, state };
}

export type { FrozenAttempt, ImageWorkflowScope, ImageWorkflowState };
