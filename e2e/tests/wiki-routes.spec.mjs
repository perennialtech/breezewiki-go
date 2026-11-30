import { test, expect } from "./fixtures.mjs";

test.describe("Real BreezeWiki routes", () => {
  test("home page search form navigates to wiki search results and article", async ({ page }) => {
    await page.goto("/", { waitUntil: "domcontentloaded" });
    await expect(page.getByRole("heading", { name: "About BreezeWiki" })).toBeVisible();

    await page.locator('input[name="wikiname"]').fill("testwiki");
    await page.locator('input[name="q"]').fill("showcase");
    await page.getByRole("button", { name: "Search" }).click();

    await expect(page).toHaveURL(/\/testwiki\/search\?q=showcase/);
    const resultLink = page.getByRole("link", { name: "Interactive Showcase" }).first();
    await expect(resultLink).toBeVisible();
    await resultLink.click();

    await expect(page).toHaveURL(/\/testwiki\/wiki\/Interactive_Showcase$/);
    await expect(page.getByRole("heading", { name: "Interactive Showcase", level: 1 })).toBeVisible();
  });

  test("search suggestions fetch through /proxy and navigate to suggested article", async ({ page }) => {
    await page.goto("/testwiki/wiki/Test_Wiki", { waitUntil: "domcontentloaded" });
    const searchInput = page.locator("#bw-search-input");
    await searchInput.click();
    await searchInput.fill("inter");

    const suggestion = page.locator("#bw-pr-search-suggestions a.bw-ss__button", {
      hasText: "Interactive Showcase",
    });
    await expect(suggestion).toBeVisible();
    await suggestion.click();

    await expect(page).toHaveURL(/\/testwiki\/wiki\/Interactive_Showcase$/);
    await expect(page.getByRole("heading", { name: "Interactive Showcase", level: 1 })).toBeVisible();
  });

  test("interactive map route renders proxied map, markers, popups, progress, and filters", async ({
    page,
  }) => {
    await page.goto("/testwiki/wiki/Map:Teyvat_Region", { waitUntil: "domcontentloaded" });
    await page.evaluate(() => localStorage.clear());
    await expect(page.getByRole("heading", { name: /Teyvat Region/i, level: 1 })).toBeVisible();

    const mapImg = page.locator(".bw-map__image");
    await expect(mapImg).toBeVisible();
    await expect
      .poll(async () => mapImg.evaluate((el) => el.complete && el.naturalWidth === 800))
      .toBe(true);

    const markers = page.locator(".bw-map__marker");
    await expect(markers).toHaveCount(2);

    const shrineMarker = page.locator(".bw-map__marker", { hasText: "S" });
    const chestMarker = page.locator(".bw-map__marker", { hasText: "C" });
    await shrineMarker.click();
    const popup = page.locator(".bw-map__popup");
    await expect(popup).toBeVisible();
    await expect(popup).toContainText("Windrise Shrine");
    await expect(popup).toContainText("Ancient shrine near the great tree.");
    await expect(page).toHaveURL(/[?&]marker=m-shrine-1/);

    await popup.locator('input[type="checkbox"]').check();
    await expect(page.locator(".bw-map__found-toggle")).toContainText("Hide found (1)");
    await page.reload({ waitUntil: "domcontentloaded" });
    await expect(page.locator(".bw-map__found-toggle")).toContainText("Hide found (1)");

    const mapSearch = page.locator(".bw-map__search");
    await mapSearch.fill("Cliffside");
    await expect(chestMarker).toBeVisible();
    await expect(shrineMarker).toBeHidden();
  });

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
});
