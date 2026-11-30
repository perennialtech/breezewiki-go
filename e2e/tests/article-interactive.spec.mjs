import { test, expect } from "./fixtures.mjs";

test.describe("Wiki article interactive features", () => {
  test("article navigation, theme, tabs, sorting, collapsibles, popups, media, and comments work end to end", async ({
    page,
  }) => {
    await page.goto("/testwiki/wiki/Interactive_Showcase", { waitUntil: "domcontentloaded" });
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
