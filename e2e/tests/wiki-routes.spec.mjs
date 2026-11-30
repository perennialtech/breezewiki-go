import { test as base, expect } from "@playwright/test";

const test = base.extend({
  page: async ({ page }, use) => {
    const errors = [];
    page.on("pageerror", (err) => errors.push(`pageerror: ${err.message}`));
    page.on("console", (msg) => {
      if (msg.type() === "error") {
        errors.push(`console.error: ${msg.text()}`);
      }
    });
    await use(page);
    expect(errors, `Unexpected browser errors:\n${errors.join("\n")}`).toEqual([]);
  },
});

test.describe("Real BreezeWiki routes", () => {
  test("home page search form navigates to wiki search results and article", async ({ page }) => {
    await page.goto("/");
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

  test("wiki article interactive features work end to end", async ({ page }) => {
    await page.goto("/testwiki/wiki/Interactive_Showcase");
    await expect(page.getByRole("heading", { name: "Interactive Showcase", level: 1 })).toBeVisible();

    // Header navigation menu opens, displays wiki navigation links, and closes on Escape.
    const browseMenu = page.locator("details.bw-header__browse");
    await browseMenu.locator("summary.bw-header__control").click();
    await expect(browseMenu).toHaveAttribute("open", "");
    await expect(browseMenu.getByRole("link", { name: "All pages" })).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(browseMenu).not.toHaveAttribute("open", "");

    // Theme switching via /set-user-settings persists via cookie and updates body class.
    await expect(page.locator("body")).toHaveClass(/theme-fandomdesktop-light/);
    const themeMenu = page.locator("details.bw-header__theme");
    await themeMenu.locator("summary").click();
    await themeMenu.getByRole("link", { name: "Dark" }).click();
    await expect(page).toHaveURL(/\/testwiki\/wiki\/Interactive_Showcase$/);
    await expect(page.locator("body")).toHaveClass(/theme-fandomdesktop-dark/);

    // WDS Tabber switches active tab and content panel.
    const statsTab = page.locator(".wds-tabs__tab", { hasText: "Stats" });
    await statsTab.click();
    await expect(statsTab).toHaveAttribute("aria-selected", "true");
    await expect(page.getByText("Stats tab body text: Attack 900.")).toBeVisible();
    await expect(page.getByText("Overview tab body text.")).toBeHidden();

    // Sortable table sorts numeric values ascending then descending.
    const table = page.locator("#items-table");
    const powerHeader = table.locator("thead th", { hasText: "Power" });
    await powerHeader.click();
    await expect(table.locator("tbody tr td:first-child")).toHaveText([
      "Amber Shield",
      "Zephyr Blade",
      "Frost Staff",
    ]);
    await powerHeader.click();
    await expect(table.locator("tbody tr td:first-child")).toHaveText([
      "Frost Staff",
      "Zephyr Blade",
      "Amber Shield",
    ]);

    // Standard collapsible and custom toggle expand hidden content.
    const standardCollapsible = page.locator("#standard-collapsible");
    await expect(page.getByText("Hidden collapsible details revealed.")).toBeHidden();
    await standardCollapsible.locator(".bw-collapse-button").click();
    await expect(page.getByText("Hidden collapsible details revealed.")).toBeVisible();

    await expect(page.getByText("Custom spoiler secret text.")).toBeHidden();
    await page.locator(".mw-customtoggle-spoiler").click();
    await expect(page.getByText("Custom spoiler secret text.")).toBeVisible();

    // Reference popup opens on focus and closes on Escape.
    const refLink = page.locator('sup.reference a[href="#cite_note-1"]');
    await refLink.focus();
    const refPopup = page.locator(".bw-ref-popup");
    await expect(refPopup).toBeVisible();
    await expect(refPopup).toContainText("Primary citation text for Interactive Showcase.");
    await page.keyboard.press("Escape");
    await expect(refPopup).toBeHidden();

    // Copy-text button and countdown timer initialize.
    await expect(page.locator(".bw-copy-button")).toBeVisible();
    await expect(page.locator(".countdown")).toContainText(/\d+d \d+h \d+m \d+s|\d+h \d+m \d+s/);

    // Gallery image loads through /proxy and opens in the modal image viewer.
    const galleryImg = page.locator(".wikia-gallery img").first();
    await expect(galleryImg).toBeVisible();
    await expect
      .poll(async () => galleryImg.evaluate((el) => el.complete && el.naturalWidth > 0))
      .toBe(true);
    await galleryImg.click();
    const viewer = page.locator("dialog.bw-image-viewer");
    await expect(viewer).toBeVisible();
    await expect(viewer).toContainText("Sample artifact caption");
    await viewer.locator("button").first().click();
    await expect(viewer).toBeHidden();

    // Back-to-top button appears after scrolling down a long page.
    await page.evaluate(() => window.scrollTo(0, 1200));
    await expect(page.locator(".bw-back-to-top")).toBeVisible();

    // Comments load asynchronously from /testwiki/comments and paginate to page 2.
    const commentsSection = page.locator("#comments");
    await expect(commentsSection).toContainText("2 comments");
    await expect(commentsSection).toContainText("First page comment from Alice.");
    await commentsSection.getByRole("button", { name: "Older comments" }).click();
    await expect(commentsSection).toContainText("Second page comment from Bob.");
  });

  test("search suggestions fetch through /proxy and navigate to suggested article", async ({ page }) => {
    await page.goto("/testwiki/wiki/Test_Wiki");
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
    await page.goto("/testwiki/wiki/Map:Teyvat_Region");
    await expect(page.getByRole("heading", { name: /Teyvat Region/i, level: 1 })).toBeVisible();

    const mapImg = page.locator(".bw-map__image");
    await expect(mapImg).toBeVisible();
    await expect
      .poll(async () => mapImg.evaluate((el) => el.complete && el.naturalWidth === 800))
      .toBe(true);

    const markers = page.locator(".bw-map__marker");
    await expect(markers).toHaveCount(2);

    // Click marker to open popup and update URL deep-link parameter.
    const shrineMarker = page.locator(".bw-map__marker", { hasText: "S" });
    const chestMarker = page.locator(".bw-map__marker", { hasText: "C" });
    await shrineMarker.click();
    const popup = page.locator(".bw-map__popup");
    await expect(popup).toBeVisible();
    await expect(popup).toContainText("Windrise Shrine");
    await expect(popup).toContainText("Ancient shrine near the great tree.");
    await expect(page).toHaveURL(/[?&]marker=m-shrine-1/);

    // Mark as found and verify persistence across reload.
    await popup.locator('input[type="checkbox"]').check();
    await expect(page.locator(".bw-map__found-toggle")).toContainText("Hide found (1)");
    await page.reload();
    await expect(page.locator(".bw-map__found-toggle")).toContainText("Hide found (1)");

    // Search filter narrows visible markers.
    const mapSearch = page.locator(".bw-map__search");
    await mapSearch.fill("Cliffside");
    await expect(chestMarker).toBeVisible();
    await expect(shrineMarker).toBeHidden();
  });

  test("category, file, recent changes, diff, all pages, and discussions routes render and link cleanly", async ({
    page,
  }) => {
    // Category route
    await page.goto("/testwiki/wiki/Category:Items");
    await expect(page.getByRole("heading", { name: "Category:Items", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Interactive Showcase" })).toBeVisible();

    // File route with proxied image and file usage
    await page.goto("/testwiki/wiki/File:Sample.png");
    await expect(page.getByRole("heading", { name: "File:Sample.png", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "Download original file" })).toBeVisible();
    await expect(page.getByRole("link", { name: "Interactive Showcase" })).toBeVisible();

    // Special:AllPages
    await page.goto("/testwiki/wiki/Special:AllPages");
    await expect(page.getByRole("link", { name: "Zephyr Blade" })).toBeVisible();

    // Special:RecentChanges -> Diff route
    await page.goto("/testwiki/wiki/Special:RecentChanges");
    const diffLink = page.locator('a[href*="oldid=100"][href*="diff=200"]').first();
    await expect(diffLink).toBeVisible();
    await diffLink.click();
    await expect(page).toHaveURL(/\/testwiki\/wiki\/Interactive_Showcase\?oldid=100&diff=200/);
    await expect(page.getByText("New sword power: 120")).toBeVisible();

    // Discussions feed with category/sort query and poll rendering
    await page.goto("/testwiki/f?catId=1&sort=trending");
    await expect(page.getByText("Community Patch Notes")).toBeVisible();
    await expect(page.getByText("Best exploration region?")).toBeVisible();
    await expect(page.getByText("Forest")).toBeVisible();
  });

  test("multilingual route, pasted Fandom URL redirect, and 404 route behave properly", async ({
    page,
    request,
  }) => {
    // Pasted Fandom URL redirects to canonical BreezeWiki path preserving fragment.
    await page.goto("/https://testwiki.fandom.com/wiki/Interactive_Showcase#Stats");
    await expect(page).toHaveURL(/\/testwiki\/wiki\/Interactive_Showcase#Stats$/);
    await expect(page.getByRole("heading", { name: "Interactive Showcase", level: 1 })).toBeVisible();

    // Multilingual route preserves language prefix in navigation and content links.
    await page.goto("/testwiki/ja/wiki/Interactive_Showcase");
    await expect(page.getByRole("heading", { name: "インタラクティブ紹介", level: 1 })).toBeVisible();
    await expect(page.getByRole("link", { name: "カテゴリ" })).toHaveAttribute("href", "/testwiki/ja/wiki/Category:Items");

    // Missing page returns HTTP 404.
    const missingRes = await request.get("/testwiki/wiki/Missing_Page");
    expect(missingRes.status()).toBe(404);
  });

  test("article route stays usable on mobile viewport without horizontal overflow", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await page.goto("/testwiki/wiki/Interactive_Showcase");
    await expect(page.getByRole("heading", { name: "Interactive Showcase", level: 1 })).toBeVisible();

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth
    );
    expect(overflow).toBeLessThanOrEqual(2);
  });
});
