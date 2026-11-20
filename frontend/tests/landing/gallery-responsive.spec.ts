import { expect, test, stubPublicAPI, type Page } from "../fixtures";

test.beforeEach(async ({ page }) => { await stubPublicAPI(page); });

async function readyGallery(page: Page) {
  const gallery = page.locator("#templates");
  await expect(gallery.locator("article")).toHaveCount(4);
  await gallery.scrollIntoViewIfNeeded();
  await page.evaluate(() => document.fonts.ready);
  for (const card of await gallery.locator("article").all()) {
    await card.scrollIntoViewIfNeeded();
    await expect.poll(() => card.evaluate(element => getComputedStyle(element.parentElement!).opacity)).toBe("1");
  }
  return gallery;
}

test("R16-T01: Vietnamese gallery fits 390px without hiding overflow", async ({ page, context, baseURL }, info) => {
  await context.addCookies([{ name: "infocraft_locale", value: "vi", url: baseURL! }]);
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.setViewportSize({ width: 390, height: 820 });
  await page.goto("/");
  const gallery = await readyGallery(page);
  const geometry = await gallery.evaluate(section => ({
    root: document.documentElement.scrollWidth,
    viewport: innerWidth,
    cards: [...section.querySelectorAll("article")].map(card => {
      const poster = card.firstElementChild!;
      return { card: card.getBoundingClientRect().width, poster: poster.getBoundingClientRect().width };
    }),
  }));
  await info.attach("gallery-geometry", { body: JSON.stringify(geometry), contentType: "application/json" });
  expect(geometry.root).toBeLessThanOrEqual(geometry.viewport);
  for (const card of geometry.cards) expect(card.poster).toBeLessThan(card.card);
});

const widths = [320, 360, 375, 390, 414, 600, 768, 850, 1024, 1440, 1920];

for (const path of ["/", "/templates"]) {
  for (const locale of ["vi", "en"]) {
    for (const theme of ["light", "dark"]) {
      test(`R16-T02–T06: ${path} ${locale} ${theme} gallery content fits all viewports`, async ({ page, context, baseURL }, info) => {
        test.setTimeout(90000);
        await context.addCookies([
          { name: "infocraft_locale", value: locale, url: baseURL! },
          { name: "infocraft_theme", value: theme, url: baseURL! },
        ]);
        await page.route("**/api/v1/auth/me", route => route.fulfill({ json: { user: {
          id: "11111111-1111-4111-8111-111111111111", displayName: "Gallery tester", email: "gallery@example.com",
        } } }));
        await page.emulateMedia({ reducedMotion: "reduce" });
        let navigatedAway = true;
        for (const width of widths) {
          await page.setViewportSize({ width, height: 820 });
          if (navigatedAway) {
            await page.goto(path);
            await readyGallery(page);
            navigatedAway = false;
          }
          const gallery = page.locator("#templates");
          await gallery.scrollIntoViewIfNeeded();
          await expect(page.locator("html")).toHaveAttribute("lang", locale);
          await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
          const layout = await gallery.evaluate(section => {
            const failures: string[] = [];
            for (const [index, card] of [...section.querySelectorAll("article")].entries()) {
              const poster = card.firstElementChild as HTMLElement;
              const box = poster.getBoundingClientRect();
              const cardBox = card.getBoundingClientRect();
              if (box.left < cardBox.left || box.right > cardBox.right) failures.push(`card ${index}: poster outside card`);
              for (const action of card.querySelectorAll("a,button")) {
                const rect = action.getBoundingClientRect();
                if (rect.left < cardBox.left || rect.right > cardBox.right || rect.bottom > cardBox.bottom) failures.push(`card ${index}: action outside card`);
              }
              if (poster.scrollWidth > poster.clientWidth || poster.scrollHeight > poster.clientHeight) failures.push(`card ${index}: content clipped`);
              for (const child of poster.querySelectorAll("h3,p,strong,span,svg")) {
                const rect = child.getBoundingClientRect();
                if (rect.left < box.left || rect.right > box.right || rect.bottom > box.bottom) failures.push(`card ${index}: ${child.tagName} outside poster`);
              }
            }
            return { failures, root: document.documentElement.scrollWidth, viewport: innerWidth,
              rootOverflow: getComputedStyle(document.documentElement).overflowX,
              bodyOverflow: getComputedStyle(document.body).overflowX };
          });
          expect(layout.root, `${path}/${locale}/${theme}/${width}`).toBeLessThanOrEqual(layout.viewport);
          expect(layout.failures, `${path}/${locale}/${theme}/${width}`).toEqual([]);
          expect([layout.rootOverflow, layout.bodyOverflow]).not.toContain("hidden");
          expect([layout.rootOverflow, layout.bodyOverflow]).not.toContain("clip");
          if (width >= 1440) {
            const poster = await gallery.locator("article > :first-child").first().boundingBox();
            expect(poster!.width / poster!.height).toBeCloseTo(3 / 4, 2);
          }
          if (width === 390 || width === 1440) {
            await page.screenshot({ path: info.outputPath(`gallery-${width}.png`), fullPage: true });
            const filter = galleryFilter(page, locale);
            await filter.focus();
            await page.keyboard.press("Tab");
            await page.keyboard.press("Shift+Tab");
            await page.keyboard.press("Space");
            await expect(page.locator("#templates article")).toHaveCount(1);
            await expect(filter).toBeFocused();
            await expect.poll(() => filter.evaluate(element => {
              const style = getComputedStyle(element);
              return element.matches(":focus-visible") && (style.boxShadow !== "none" || (style.outlineStyle !== "none" && parseFloat(style.outlineWidth) > 0));
            })).toBe(true);
            await page.locator("#templates a").focus();
            await expect(page.locator("#templates a")).toBeFocused();
            await expect.poll(() => page.locator("#templates a").evaluate(element => {
              const style = getComputedStyle(element);
              return element.matches(":focus-visible") && (style.boxShadow !== "none" || (style.outlineStyle !== "none" && parseFloat(style.outlineWidth) > 0));
            })).toBe(true);
            expect(await page.locator("#templates a").evaluate(element => {
              const rect = element.getBoundingClientRect();
              for (let parent = element.parentElement; parent; parent = parent.parentElement) {
                const style = getComputedStyle(parent), box = parent.getBoundingClientRect();
                if (["hidden", "clip", "auto", "scroll"].includes(style.overflowX) && (rect.left - 4 < box.left || rect.right + 4 > box.right)) return false;
                if (["hidden", "clip", "auto", "scroll"].includes(style.overflowY) && (rect.top - 4 < box.top || rect.bottom + 4 > box.bottom)) return false;
              }
              return rect.left >= 4 && rect.right <= innerWidth - 4;
            })).toBe(true);
            await page.screenshot({ path: info.outputPath(`gallery-focus-${width}.png`), fullPage: true });
            await page.keyboard.press("Enter");
            await expect(page).toHaveURL(path === "/templates" ? /\/playground$/ : /\/editor-demo$/);
            navigatedAway = true;
          }
        }
      });
    }
  }
}

test("R16-T06: normal motion settles without changing the 390px layout", async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 820 });
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await page.goto("/");
  await readyGallery(page);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
});

function galleryFilter(page: Page, locale: string) {
  return page.locator("#templates").getByRole("button", { name: locale === "vi" ? "Dữ liệu" : "Data", exact: true });
}
