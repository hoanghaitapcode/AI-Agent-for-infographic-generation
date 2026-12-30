"use client";

import { useEffect, useState } from "react";
import { readJsonObject, requestJson } from "@/lib/api/client";
import type { ImageQuality } from "./sizes";

function isVnd(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value >= 0;
}

function isQuality(value: unknown): value is ImageQuality {
  return value === "low" || value === "medium" || value === "high";
}

// The server selects the model's price list. These are pre-prompt estimates,
// never a charge or a value submitted with a generation request.
function readPricing(value: unknown) {
  const { defaultSize, defaultQuality, tiers, editSurchargeVnd, validUntil } = readJsonObject(value);
  const expiresAt = typeof validUntil === "string" ? Date.parse(validUntil) : NaN;
  if (!Number.isFinite(expiresAt) || expiresAt <= Date.now() || typeof defaultSize !== "string" ||
      !isQuality(defaultQuality) || !Array.isArray(tiers) || !isVnd(editSurchargeVnd)) {
    throw new TypeError("Invalid or expired GPTi2 pricing.");
  }

  const prices = new Map<string, number>();
  for (const tier of tiers) {
    const { size, quality, priceVnd } = readJsonObject(tier);
    if (typeof size !== "string" || !isQuality(quality) || !isVnd(priceVnd) ||
        priceVnd === 0 || prices.has(`${size}/${quality}`)) {
      throw new TypeError("Invalid GPTi2 tier.");
    }
    prices.set(`${size}/${quality}`, priceVnd);
  }
  const generate = (size: string, quality: ImageQuality) => prices.get(`${size}/${quality}`);
  const base = generate(defaultSize, defaultQuality);
  if (base === undefined || !isVnd(base + editSurchargeVnd)) throw new TypeError("Invalid GPTi2 edit price.");
  const edit = (size = defaultSize, inputCount = 1) => {
    const tier = generate(size, defaultQuality);
    if (tier === undefined) return undefined;
    const price = tier + editSurchargeVnd * inputCount;
    return isVnd(price) ? price : undefined;
  };
  return { expiresAt, generate, edit };
}

export function useImagePricing(epoch: number | null) {
  const [snapshot, setSnapshot] = useState<{ epoch: number; data: ReturnType<typeof readPricing> } | null>(null);
  if (snapshot && snapshot.epoch !== epoch) setSnapshot(null);

  useEffect(() => {
    if (epoch === null) return;
    const controller = new AbortController();
    const { signal } = controller;
    let timer: ReturnType<typeof setTimeout>;
    async function load() {
      if (epoch === null || signal.aborted) return;
      try {
        const data = await requestJson("/api/v1/images/pricing", { signal, timeoutMs: 5000 }, readPricing);
        if (signal.aborted) return;
        setSnapshot({ epoch, data });
        timer = setTimeout(() => {
          setSnapshot(null);
          void load();
        }, Math.min(data.expiresAt - Date.now(), 300_000));
      } catch {
        // Don't poll a failing service. Retry only when the user returns.
        if (!signal.aborted) window.addEventListener("focus", load, { once: true });
      }
    }
    void load();
    return () => {
      clearTimeout(timer);
      window.removeEventListener("focus", load);
      controller.abort();
    };
  }, [epoch]);

  return snapshot?.epoch === epoch ? snapshot.data : null;
}
