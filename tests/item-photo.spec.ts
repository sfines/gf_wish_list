import { test, expect } from "@playwright/test";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { signUpAndCreateWishlist, stubThirdParties } from "./helpers";

// The photo fixture is a 1x1 PNG. The API must have GCS_BUCKET set and be able to
// write and sign for that bucket (see api/README.md); otherwise uploads answer 503
// and these tests fail on purpose.
const fixture = path.join(path.dirname(fileURLToPath(import.meta.url)), "fixtures", "photo.png");

test.describe("Item photos", () => {
  test("adds an item with a photo, then removes the photo", async ({ page }) => {
    await stubThirdParties(page);
    await signUpAndCreateWishlist(page);

    const title = `Photo item ${Date.now()}`;
    await page.getByRole("button", { name: "Add Item" }).click();
    await page.getByLabel("Title").fill(title);
    await page.getByLabel("Photo file").setInputFiles(fixture);
    await expect(page.getByAltText("Photo preview")).toBeVisible();
    await page.getByRole("button", { name: "Add Item" }).last().click();

    // The new item shows its photo, served through a signed URL.
    const card = page.locator("div.flex.items-start", { hasText: title });
    await expect(card.getByRole("img", { name: title })).toHaveAttribute(
      "src",
      /X-Goog-Signature=/,
    );

    // Remove it again from the edit dialog.
    await card.getByRole("button", { name: "Edit item" }).click();
    await expect(page.getByRole("button", { name: "Remove photo" })).toBeVisible();
    await page.getByRole("button", { name: "Remove photo" }).click();
    await page.getByRole("button", { name: "Save Changes" }).click();

    await expect(card.getByText("No Image")).toBeVisible();
    await expect(card.getByRole("img", { name: title })).toHaveCount(0);
  });

  test("refuses a file over the size limit before sending anything", async ({ page }) => {
    await stubThirdParties(page);
    await signUpAndCreateWishlist(page);

    await page.getByRole("button", { name: "Add Item" }).click();
    await page.getByLabel("Photo file").setInputFiles({
      name: "huge.png",
      mimeType: "image/png",
      buffer: Buffer.alloc(5 * 1024 * 1024 + 1),
    });

    await expect(page.getByRole("alert")).toHaveText("The image is larger than 5 MiB.");
    await expect(page.getByAltText("Photo preview")).toHaveCount(0);
  });
});
