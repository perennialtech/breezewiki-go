import { defineConfig, devices } from "@playwright/test";

const port = Number(process.env.E2E_PORT || 18416);
const baseURL = `http://127.0.0.1:${port}`;
const serverCommand = process.env.E2E_SERVER_BIN
  ? `${process.env.E2E_SERVER_BIN} -addr 127.0.0.1:${port} -root ..`
  : `go run ./server -addr 127.0.0.1:${port} -root ..`;

export default defineConfig({
  testDir: "./tests",
  // Keep each project's tests on a single worker so Chromium, Firefox, and
  // WebKit execute concurrently with only one browser process launch per engine.
  fullyParallel: false,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  workers: process.env.CI ? 4 : 6,
  reporter: process.env.CI ? [["github"], ["list"]] : "list",
  use: {
    baseURL,
    reducedMotion: "reduce",
    trace: "on-first-retry",
  },
  webServer: {
    command: serverCommand,
    url: baseURL,
    reuseExistingServer: !process.env.CI,
    timeout: 30_000,
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "firefox",
      use: { ...devices["Desktop Firefox"] },
    },
    {
      name: "webkit",
      use: { ...devices["Desktop Safari"] },
    },
  ],
});
