import { useEffect, useState } from "react";
import type { ImageLayout, VisualStyle } from "@/features/images/api";
import { suggestDesigns, type DesignReview } from "./designSuggestions";

type Context = {
  projectId: string;
  accountScope: string | null;
  prompt: string;
  locale: "vi" | "en";
  layouts?: ImageLayout[];
  styles?: VisualStyle[];
};

type Request = Context & {
  controller: AbortController;
  open: boolean;
  review?: DesignReview | null;
};

export function useDesignSuggestions(context: Context) {
  const { projectId, accountScope, layouts, styles, locale } = context;
  const prompt = context.prompt.trim();
  const [request, setRequest] = useState<Request | null>(null);
  if (request && (request.prompt !== prompt || request.projectId !== projectId || request.locale !== locale ||
    request.accountScope !== accountScope || request.layouts !== layouts || request.styles !== styles)) {
    setRequest(null);
  }
  const controller = request?.controller;
  useEffect(() => () => controller?.abort(), [controller]);

  async function toggle() {
    if (request) {
      setRequest(request.review && request.review.source !== "offline" ? { ...request, open: !request.open } : null);
      return;
    }
    if (!accountScope || !prompt || !layouts?.length || !styles?.length) return;
    const pending = { ...context, prompt, open: true, controller: new AbortController() };
    setRequest(pending);
    const review = await suggestDesigns(projectId, prompt, locale, layouts, styles, pending.controller.signal)
      .catch(() => null);
    if (!pending.controller.signal.aborted) {
      setRequest(current => current === pending ? { ...current, review } : current);
    }
  }

  return {
    available: Boolean(layouts?.length && styles?.length),
    open: request?.open ?? false,
    pending: request !== null && request.review === undefined,
    review: request?.review,
    cancelPending() {
      if (request && request.review === undefined) setRequest(null);
    },
    toggle,
  };
}
