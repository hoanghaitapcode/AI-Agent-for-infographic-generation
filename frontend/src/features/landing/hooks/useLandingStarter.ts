import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { useRouter } from "next/navigation";
import { getMe } from "@/features/auth/api";
import { createProject } from "@/features/projects/api";
import { APIError } from "@/lib/api/client";
import { LANDING_DRAFT_KEY, REQUEST_TIMEOUT_MS, generationDraftKey } from "@/lib/constants/generation";
import { ROUTES, generationRoute } from "@/lib/constants/routes";
import { readPromptDraft } from "@/lib/generation-draft";
import { PROJECT_NAME_MAX_LENGTH } from "../constants";
import type { PromptDraft } from "@/types/generation";

const subscribeDraft = () => () => {};
function getDraftPrompt() {
  try { return readPromptDraft(sessionStorage.getItem(LANDING_DRAFT_KEY))?.prompt ?? ""; }
  catch { return ""; }
}
const getServerPrompt = () => "";

export function useLandingStarter() {
  const router = useRouter();
  const draftPrompt = useSyncExternalStore(subscribeDraft, getDraftPrompt, getServerPrompt);
  const [editedPrompt, setPrompt] = useState<string | null>(null);
  const prompt = editedPrompt ?? draftPrompt;
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const request = useRef<AbortController | null>(null);
  const mounted = useRef(false);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  async function start() {
    if (request.current || !prompt.trim()) return;
    const draft: PromptDraft = { prompt: prompt.trim() };
    setError(null);
    try { sessionStorage.setItem(LANDING_DRAFT_KEY, JSON.stringify(draft)); }
    catch { setError("storageError"); return; }
    const controller = new AbortController();
    request.current = controller;
    const timeout = window.setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    let navigating = false;
    setPending(true);
    try {
      const user = await getMe(controller.signal);
      if (!mounted.current) return;
      controller.signal.throwIfAborted();
      const result = await createProject(Array.from(draft.prompt).slice(0, PROJECT_NAME_MAX_LENGTH).join(""), controller.signal);
      if (!mounted.current) return;
      controller.signal.throwIfAborted();
      try {
        sessionStorage.setItem(generationDraftKey(user.id, result.project.id), JSON.stringify(draft));
        sessionStorage.removeItem(LANDING_DRAFT_KEY);
      } catch { setError("storageError"); return; }
      navigating = true;
      router.push(generationRoute(result.project.id));
    } catch (cause) {
      if (!mounted.current) return;
      if (cause instanceof APIError && cause.status === 401) {
        navigating = true;
        router.push(`${ROUTES.login}?next=${encodeURIComponent(`${ROUTES.home}#start`)}`);
      } else setError("startError");
    } finally {
      window.clearTimeout(timeout);
      if (!navigating) {
        request.current = null;
        if (mounted.current) setPending(false);
      }
    }
  }

  return { prompt, setPrompt, pending, error, start };
}
