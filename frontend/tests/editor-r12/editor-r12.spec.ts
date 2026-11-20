import { expect, test, type Page } from "@playwright/test";
import source from "../../../docs/contracts/fixtures/document-example.json";

const projectId = "11111111-1111-4111-8111-111111111111";
const jobId = "22222222-2222-4222-8222-222222222222";

type CapabilityMode = "mock" | "real" | "unavailable";

const capabilityJSON = (mode: CapabilityMode) => ({
  providerMode: mode,
  imageGeneration: { available: mode !== "unavailable", providerMode: mode },
});

/**
 * Full editor surface: auth, document, versions, capabilities, image jobs.
 * R07 contract shapes only — no real backend.
 */
async function mockEditor(
  page: Page,
  options: {
    capability?: CapabilityMode | "error";
    jobMode?: "mock" | "real" | undefined;
  } = {}
) {
  const { capability = "real", jobMode } = options;
  let document = structuredClone(source);
  const saves: typeof document[] = [];
  let capabilitiesServed = 0;
  await page.route("**/api/v1/**", async (route) => {
    const path = new URL(route.request().url()).pathname;
    if (path.endsWith("/auth/me")) {
      return route.fulfill({
        json: { user: { id: projectId, displayName: "R12 Tester", email: "r12@example.com" } },
      });
    }
    if (path.endsWith("/capabilities")) {
      capabilitiesServed += 1;
      if (capability === "error" && capabilitiesServed <= 1) {
        return route.fulfill({
          status: 503,
          json: { error: { code: "dependency_unavailable", message: "upstream down" } },
        });
      }
      const mode = capability === "error" ? "real" : capability;
      return route.fulfill({ json: capabilityJSON(mode) });
    }
    if (path.endsWith("/document")) {
      if (route.request().method() === "PUT") {
        document = {
          ...route.request().postDataJSON().spec,
          revision: document.revision + 1,
        };
        saves.push(document);
      }
      return route.fulfill({ json: document });
    }
    if (path.endsWith("/versions")) {
      return route.fulfill({
        json: {
          items: [
            { revision: 3, createdAt: "2026-10-22T10:00:00Z" },
            { revision: 2, createdAt: "2026-10-22T09:00:00Z" },
            { revision: 1, createdAt: "2026-10-22T08:00:00Z" },
          ],
          limit: 20,
          offset: 0,
        },
      });
    }
    if (/\/versions\/\d+$/.test(path)) {
      const revision = Number(path.split("/").pop());
      return route.fulfill({ json: { ...document, revision } });
    }
    if (path.endsWith("/images/generate")) {
      const body = route.request().postDataJSON();
      return route.fulfill({
        json: {
          ...body,
          projectId,
          jobId,
          status: "queued",
          providerMode: jobMode ?? capabilityJSON("real").providerMode,
        },
      });
    }
    if (path.endsWith(`/jobs/${jobId}`)) {
      return route.fulfill({
        json: {
          jobId,
          status: "succeeded",
          projectId,
          targetId: "illustration-01",
          baseRevision: 1,
          providerMode: jobMode ?? "real",
          resultAssetId: "44444444-4444-4444-4444-444444444444",
          createdAt: "2026-10-22T10:00:00Z",
          updatedAt: "2026-10-22T10:00:05Z",
        },
      });
    }
    if (path.endsWith("/assets/44444444-4444-4444-4444-444444444444")) {
      return route.fulfill({
        contentType: "image/png",
        body: Buffer.from(
          "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+/l9sAAAAASUVORK5CYII=",
          "base64"
        ),
      });
    }
    if (path.endsWith("/jobs/latest")) {
      return route.fulfill({ status: 404, json: { error: { code: "not_found", message: "none" } } });
    }
    return route.fallback();
  });
  return { saves };
}

async function openEditor(
  page: Page,
  baseURL: string,
  locale: "vi" | "en" = "en",
  theme: "light" | "dark" = "light"
) {
  await page.context().addCookies([
    { name: "infocraft_locale", value: locale, url: baseURL },
    { name: "infocraft_theme", value: theme, url: baseURL },
  ]);
  await page.goto(`/projects/${projectId}/edit`);
  await expect(page.getByRole("tab", { name: locale === "vi" ? /Văn bản AI/ : /AI text/ })).toBeVisible();
}

const noMissingMessages = (page: Page, sink: string[]) => {
  page.on("console", (message) => {
    if (/MISSING_MESSAGE|INVALID_MESSAGE/.test(message.text())) sink.push(message.text());
  });
};

/** Success toasts linger 4.5s and overlay the sidebar tabs. */
async function settleToasts(page: Page) {
  await expect(page.getByRole("region", { name: "Action notifications" }).getByRole("alert")).toHaveCount(0, { timeout: 10000 }).catch(() => {});
}

const historyHeadingName = (locale: "vi" | "en") =>
  locale === "vi" ? "Lịch sử phiên bản" : "Version history";
const previewName = (locale: "vi" | "en", revision: number) =>
  locale === "vi" ? `Xem trước phiên bản r${revision}` : `Preview version r${revision}`;
const promptBox = (page: Page) => page.locator('textarea[maxlength="2000"]');
const generateButton = (page: Page, locale: "vi" | "en") =>
  page.getByRole("button", { name: locale === "vi" ? /Sinh ảnh mới/ : /Generate image/ });

test("R12-T06: history tab exposes tablist semantics, arrow keys, dialog Escape and focus restore", async ({ page, baseURL }, info) => {
  const problems: string[] = [];
  noMissingMessages(page, problems);
  await mockEditor(page);
  await openEditor(page, baseURL!, "en");

  const tablist = page.getByRole("tablist");
  await expect(tablist).toBeVisible();
  await expect(page.getByRole("tab")).toHaveCount(3);
  await expect(page.getByRole("tab", { name: /AI text/ })).toHaveAttribute("aria-selected", "true");

  await page.getByRole("tab", { name: /AI text/ }).focus();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("tab", { name: /Illustrations/ })).toHaveAttribute("aria-selected", "true");
  await page.keyboard.press("End");
  await expect(page.getByRole("tab", { name: /History & Export/ })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByRole("tabpanel")).toHaveAttribute("aria-labelledby", "editor-tab-history");

  const preview = page.getByRole("button", { name: "Preview version r1" });
  await preview.click();
  const dialog = page.getByRole("dialog", { name: "Preview version r1" });
  await expect(dialog).toBeVisible();
  await expect(dialog).toHaveAttribute("aria-modal", "true");
  await page.screenshot({ path: info.outputPath("history-preview-light-en.png"), fullPage: true });

  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(preview).toBeFocused();

  // Wrap-around in the other direction.
  await page.getByRole("tab", { name: /History & Export/ }).focus();
  await page.keyboard.press("ArrowLeft");
  await expect(page.getByRole("tab", { name: /Illustrations/ })).toHaveAttribute("aria-selected", "true");
  expect(problems).toEqual([]);
});

test("R12-T02: vi/en × light/dark history and image panels stay readable with no missing keys", async ({ page, baseURL }, info) => {
  for (const locale of ["vi", "en"] as const) {
    for (const theme of ["light", "dark"] as const) {
      const problems: string[] = [];
      noMissingMessages(page, problems);
      await mockEditor(page);
      await openEditor(page, baseURL!, locale, theme);
      await expect(page.locator("html")).toHaveAttribute("data-theme", theme);

      await page.getByRole("tab", { name: locale === "vi" ? /Lịch sử & Xuất/ : /History & Export/ }).click();
      await expect(page.getByRole("heading", { name: historyHeadingName(locale) })).toBeVisible();
      await expect(page.getByRole("button", { name: previewName(locale, 2) })).toBeVisible();
      await page.screenshot({ path: info.outputPath(`history-${locale}-${theme}.png`), fullPage: true });

      await page.getByRole("tab", { name: locale === "vi" ? /Ảnh minh họa/ : /Illustrations/ }).click();
      await expect(page.getByText(locale === "vi" ? "Chế độ sinh ảnh hiện tại" : "Current image mode")).toBeVisible();
      await page.screenshot({ path: info.outputPath(`image-${locale}-${theme}.png`), fullPage: true });
      expect(problems).toEqual([]);
    }
  }
});

test("R12-T03: theme and locale switches keep the dirty prompt and the open preview", async ({ page, baseURL }) => {
  await mockEditor(page);
  await openEditor(page, baseURL!, "en");

  await page.getByRole("tab", { name: /Illustrations/ }).click();
  const prompt = promptBox(page);
  await prompt.fill("A coastal city with soft light");
  await expect(prompt).toHaveValue("A coastal city with soft light");

  await page.getByRole("button", { name: "Switch to dark mode" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(prompt).toHaveValue("A coastal city with soft light");

  // Locale switch must not remount the image panel or drop the prompt.
  await page.getByRole("group", { name: "Language", exact: true })
    .getByRole("button", { name: "Tiếng Việt", exact: true }).click();
  await expect(page.getByRole("tab", { name: /Văn bản AI/ })).toBeVisible();
  await expect(promptBox(page)).toHaveValue("A coastal city with soft light");
  await settleToasts(page);
  await page.getByRole("button", { name: "Chuyển sang giao diện sáng" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  await expect(promptBox(page)).toHaveValue("A coastal city with soft light");

  // An open preview flow still works after both switches: history state and
  // cached snapshots were not dropped by the locale/theme re-renders.
  await page.getByRole("tab", { name: /Lịch sử & Xuất/ }).click();
  await page.getByRole("button", { name: "Xem trước phiên bản r2" }).click();
  await expect(page.getByRole("dialog", { name: "Xem trước phiên bản r2" })).toBeVisible();
  await expect(page.getByRole("dialog", { name: "Xem trước phiên bản r2" })).toHaveAttribute("aria-modal", "true");
});

test("R12-T04: a real capability labels the current mode truthfully", async ({ page, baseURL }) => {
  await mockEditor(page, { capability: "real" });
  await openEditor(page, baseURL!, "en");
  await page.getByRole("tab", { name: /Illustrations/ }).click();
  await expect(page.getByText("Current image mode: real")).toBeVisible();
  await promptBox(page).fill("A coastal city");
  await expect(generateButton(page, "en")).toBeEnabled();
});

test("R12-T04: an unavailable capability locks new requests and explains why", async ({ page, baseURL }) => {
  await mockEditor(page, { capability: "unavailable" });
  await openEditor(page, baseURL!, "en");
  await page.getByRole("tab", { name: /Illustrations/ }).click();
  await expect(page.getByText("Current image mode: unavailable")).toBeVisible();
  await expect(page.getByText(/New requests are disabled; existing results are kept/)).toBeVisible();
  await promptBox(page).fill("A coastal city");
  await expect(generateButton(page, "en")).toBeDisabled();
});

test("R12-T05: a historical job mode follows the job while the current capability stays separate", async ({ page, baseURL }) => {
  await mockEditor(page, { capability: "real", jobMode: "mock" });
  await openEditor(page, baseURL!, "en");
  await page.getByRole("tab", { name: /Illustrations/ }).click();
  await expect(page.getByText("Current image mode: real")).toBeVisible();

  await promptBox(page).fill("An illustrated garden");
  await generateButton(page, "en").click();

  // The finished result reports ITS OWN persisted mode, not the current capability.
  await expect(page.getByText("Provider: mock")).toBeVisible();
  await expect(page.getByText("Current image mode: real")).toBeVisible();
});

test("R12-T07: long translated copy never overflows at 320px or 390px", async ({ page, baseURL }, info) => {
  for (const locale of ["vi", "en"] as const) {
    for (const width of [320, 390]) {
      await mockEditor(page);
      await openEditor(page, baseURL!, locale);
      await page.setViewportSize({ width, height: 844 });
      await page.getByRole("tab", { name: locale === "vi" ? /Lịch sử & Xuất/ : /History & Export/ }).click();
      await expect(page.getByRole("heading", { name: historyHeadingName(locale) })).toBeVisible();
      const listFits = await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth
      );
      expect(listFits, `history list overflow ${locale} ${width}px`).toBe(true);

      await page.getByRole("button", { name: previewName(locale, 1) }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
      const dialogFits = await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth
      );
      expect(dialogFits, `preview dialog overflow ${locale} ${width}px`).toBe(true);
      await page.screenshot({ path: info.outputPath(`overflow-${locale}-${width}.png`), fullPage: true });
      await page.keyboard.press("Escape");
    }
  }
});

test("R12-T08: a capability failure shows a localized retry and never claims a mode", async ({ page, baseURL }) => {
  await mockEditor(page, { capability: "error" });
  await openEditor(page, baseURL!, "en");
  await page.getByRole("tab", { name: /Illustrations/ }).click();
  await expect(page.getByText("Could not check the image mode.")).toBeVisible();
  await expect(page.getByText(/Current image mode:/)).toHaveCount(0);
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await expect(page.getByText("Current image mode: real")).toBeVisible();
});
