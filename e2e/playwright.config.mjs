import { defineConfig, devices } from "@playwright/test";

const port = Number(process.env.E2E_PORT || 18416);
const baseURL = `http://127.0.0.1:${port}`;
const serverCommand = process.env.E2E_SERVER_BIN
  ? `${process.env.E2E_SERVER_BIN} -addr 127.0.0.1:${port}`
  : `go run ./server -addr 127.0.0.1:${port} -root ..`;

export default defineConfig({
  testDir: "./tests",
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  workers: process.env.CI ? 2 : undefined,
  reporter: process.env.CI ? [["github"], ["list"]] : "list",
  use: {
    baseURL,
    trace: "on-first-retry",
  },
  webServer: {
    command: serverCommand,
    url: baseURL,
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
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
