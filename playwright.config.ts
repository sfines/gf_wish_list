import { defineConfig, devices } from "@playwright/test";

// The e2e suite runs in Chromium and Firefox by default (`pnpm test:e2e`);
// pick one with `--project=chromium` or `--project=firefox`.
//
// Chromium is Playwright's own build. To run the same project in the Google
// Chrome installed on this machine instead, set PW_CHANNEL=chrome.
export default defineConfig({
  testDir: "./tests",
  use: {
    baseURL: process.env.BASE_URL || "http://localhost:8092",
    headless: true,
  },
  projects: [
    {
      name: "chromium",
      use: {
        ...devices["Desktop Chrome"],
        channel: process.env.PW_CHANNEL || undefined,
      },
    },
    { name: "firefox", use: { ...devices["Desktop Firefox"] } },
  ],
});
