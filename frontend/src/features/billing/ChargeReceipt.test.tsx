import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n } from "@/i18n/testing";
import { ChargeReceipt } from "./ChargeReceipt";

afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

it("refreshes a delivered job awaiting cost without starting a second job", async () => {
  const jobId = "22222222-2222-4222-8222-222222222222";
  const fetcher = vi.fn(async () => Response.json({
    jobId, status: "succeeded", projectId: "one",
    creditCharge: { state: "captured", reservedCredits: 500, chargedCredits: 480 },
  }));
  vi.stubGlobal("fetch", fetcher);
  renderWithI18n(<ChargeReceipt jobId={jobId} charge={{ state: "awaiting_cost", reservedCredits: 500, chargedCredits: null }} />);
  expect(screen.getByText(/Chờ đối soát/)).toBeTruthy();
  fireEvent.focus(window);
  await screen.findByText(/Đã trừ 480 credit · Trả lại 20 credit/);
  fireEvent.focus(window);
  expect(fetcher).toHaveBeenCalledTimes(1);
  expect(fetcher).toHaveBeenCalledWith("/api/v1/jobs/" + jobId, expect.objectContaining({ method: "GET" }));
});
