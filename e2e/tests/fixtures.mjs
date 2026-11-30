import { test as base, expect } from "@playwright/test";

export const test = base.extend({
  sharedContext: [
    async ({ browser }, use) => {
      const context = await browser.newContext({ reducedMotion: "reduce" });
      await use(context);
      await context.close();
    },
    { scope: "worker" },
  ],
  sharedPage: [
    async ({ sharedContext }, use) => {
      const page = await sharedContext.newPage();
      await use(page);
      await page.close();
    },
    { scope: "worker" },
  ],
  page: async ({ sharedContext, sharedPage }, use) => {
    await sharedContext.clearCookies();
    await sharedPage.setViewportSize({ width: 1280, height: 720 });
    const errors = [];
    const onPageError = (err) => errors.push(`pageerror: ${err.message}`);
    const onConsole = (msg) => {
      if (msg.type() === "error") {
        errors.push(`console.error: ${msg.text()}`);
      }
    };
    sharedPage.on("pageerror", onPageError);
    sharedPage.on("console", onConsole);
    try {
      await use(sharedPage);
    } finally {
      sharedPage.off("pageerror", onPageError);
      sharedPage.off("console", onConsole);
    }
    expect(errors, `Unexpected browser errors:\n${errors.join("\n")}`).toEqual([]);
  },
});

export { expect };
