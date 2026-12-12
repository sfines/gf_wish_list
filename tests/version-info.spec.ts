import { test, expect, Page } from "@playwright/test";
import { readFileSync } from "node:fs";
import { signUp, stubThirdParties } from "./helpers";

// The corner icon tells you which release you are on. It lives outside App, so
// it must be there on every screen, signed in or not.

const { version } = JSON.parse(readFileSync("package.json", "utf8")) as {
  version: string;
};
const LATEST = "490f9d7e979be3cccdb4b6bf9e713be4d06818cb";

// GitHub is where the latest release is looked up. Tests never call it for real.
async function stubGitHub(page: Page, outcome: "ok" | "down" = "ok") {
  await page.route("https://api.github.com/**", (route) =>
    outcome === "down"
      ? route.abort()
      : route.fulfill({
          status: 200,
          contentType: "application/vnd.github.sha",
          headers: { "access-control-allow-origin": "*" },
          body: LATEST,
        })
  );
}

const icon = (page: Page) =>
  page.getByRole("button", { name: "Version information" });
const row = (page: Page, label: "App" | "API") =>
  page.locator("dt", { hasText: label }).locator("..");

test.describe("Version icon", () => {
  test("shows the app and API versions on the sign-in page", async ({ page }) => {
    await stubThirdParties(page);
    await stubGitHub(page);
    await page.goto("/");

    await expect(icon(page)).toBeVisible();
    // Nothing is shown, and nothing is looked up, until it is clicked.
    await expect(page.getByText(`v${version}`)).toHaveCount(0);

    await icon(page).click();
    await expect(row(page, "App")).toContainText(`v${version}`);
    // The API answers GET /version: "dev build" when run unstamped, as it is
    // locally, or its release when built by a deploy.
    await expect(row(page, "API")).toContainText(/dev build|v\d+\.\d+\.\d+/);
    await expect(page.getByText("Unavailable")).toHaveCount(0);
  });

  test("is there once signed in, and closes with Escape", async ({ page }) => {
    await stubThirdParties(page);
    await stubGitHub(page);
    const user = await signUp(page);

    await expect(page.getByText(`Welcome, ${user.name}`)).toBeVisible();
    await icon(page).click();
    await expect(row(page, "App")).toContainText(`v${version}`);
    await page.keyboard.press("Escape");
    await expect(row(page, "App")).toHaveCount(0);
  });

  test("still shows the versions when the latest release cannot be looked up", async ({
    page,
  }) => {
    await stubThirdParties(page);
    await stubGitHub(page, "down");
    await page.goto("/");

    await icon(page).click();
    await expect(page.getByText(/couldn.t check for the latest release/i)).toBeVisible();
    await expect(row(page, "App")).toContainText(`v${version}`);
  });
});
