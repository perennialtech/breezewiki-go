import { test, expect } from "./fixtures.mjs";

test.describe("Search and interactive map routes", () => {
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
});
