import { useState } from "react";
import { isImageProvider, parseImageBilling } from "@/features/image-billing/payload";
import type { ImageBillingSelection } from "@/features/image-billing";
import { ASPECT_RATIOS, QUALITY_OPTIONS, RESOLUTION_TIERS } from "@/features/images/sizes";

export function quickSettings(input: unknown) {
  const value = input && typeof input === "object" ? input as Record<string, unknown> : {};
  const billing = value.selected;
  const selected: ImageBillingSelection = parseImageBilling(billing) ??
    (billing && typeof billing === "object" && "source" in billing && billing.source === "user" &&
      "provider" in billing && isImageProvider(billing.provider)
      ? {source:"user", provider: billing.provider, credentialId:null} : {source:"platform"});
  return {
    aspectRatio: ASPECT_RATIOS.find(entry => entry.id === value.aspectRatio)?.id ?? "1:1" as const,
    resolution: RESOLUTION_TIERS.find(entry => entry.id === value.resolution)?.id ?? "1k" as const,
    quality: QUALITY_OPTIONS.find(entry => entry.id === value.quality)?.id ?? "low" as const,
    selected,
  };
}

function restore(key: string | null) {
  try {
    return {key, value: quickSettings(key && JSON.parse(localStorage.getItem(key) ?? "null"))};
  } catch { return {key, value: quickSettings(null)}; }
}

export function useQuickSettings(owner: string | null | undefined, project: string, artifact?: string) {
  const key = owner && artifact ? JSON.stringify(["studio.quick.v1", owner, project, artifact]) : null;
  const [stored, setStored] = useState(() => restore(key));
  if (stored.key !== key) setStored(restore(key));
  function update(changes: Partial<ReturnType<typeof quickSettings>>) {
    const value = quickSettings({...stored.value, ...changes});
    setStored({key, value});
    try { if (key) localStorage.setItem(key, JSON.stringify(value)); } catch { /* Session only. */ }
  }
  return {...stored.value, update};
}
