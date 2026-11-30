import { test, expect } from "./fixtures.mjs";

test.describe("Real BreezeWiki routes", () => {
  test("category, file, recent changes, diff, all pages, and discussions routes render and link cleanly", async ({
    page,
  }) => {
    await page.goto("/testwiki/wiki/Category:Items", { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { name: "Category:Items", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Interactive Showcase" })).toBeVisible();

    await page.goto("/testwiki/wiki/File:Sample.png", { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { name: "File:Sample.png", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Download original file" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Interactive Showcase" })).toBeVisible();

    await page.goto("/testwiki/wiki/Special:AllPages", { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("link", { name: "Zephyr Blade" })).toBeVisible();

    await page.goto("/testwiki/wiki/Special:RecentChanges", { waitUntil: "domcontentloaded" });
    const diffLink = page.locator('a[href*="oldid=100"][href*="diff=200"]').first();
    await expect(diffLink).toBeVisible();
    await diffLink.click();
    await expect(page).toHaveURL(/\/testwiki\/wiki\/Interactive_Showcase\?oldid=100&diff=200/);
    await expect(page.getByText("New sword power: 120")).toBeVisible();

    await page.goto("/testwiki/f?catId=1&sort=trending", { waitUntil: "domcontentloaded" });
    await expect(page.getByText("Community Patch Notes")).toBeVisible();
    await expect(page.getByText("Best exploration region?")).toBeVisible();
    await expect(page.getByText("Forest")).toBeVisible();
  });

  test("multilingual route, pasted Fandom URL redirect, and 404 route behave properly", async ({
    page,
    request,
  }) => {
    await page.goto("/https://testwiki.fandom.com/wiki/Interactive_Showcase#Stats", {
      waitUntil: "domcontentloaded",
    });
    await expect(page).toHaveURL(/\/testwiki\/wiki\/Interactive_Showcase#Stats$/);
    await expect(page.getByRole("heading", { name: "Interactive Showcase", level: 1 })).toBeVisible();

    await page.goto("/testwiki/ja/wiki/Interactive_Showcase", { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { name: "インタラクティブ紹介", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "カテゴリ" })).toHaveAttribute(
      "href",
      "/testwiki/ja/wiki/Category:Items"
    );

    const missingRes = await request.get("/testwiki/wiki/Missing_Page");
    expect(missingRes.status()).toBe(404);
  });

  test("article route stays usable on mobile viewport without horizontal overflow", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/testwiki/wiki/Interactive_Showcase", { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { name: "Interactive Showcase", level: 1 })).toBeVisible();

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(overflow).toBeLessThanOrEqual(2);
  });
});
