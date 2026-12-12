import { expect, Page } from "@playwright/test";
import { randomBytes } from "node:crypto";

// Every call must produce a distinct account. Tests run in parallel, and
// Date.now() plus a small random number collided now and then, so two workers
// signed up with the same email; Supabase Auth answers the loser with a 500
// ("Database error saving new user", a unique violation on the email) or a 409.
export const createTestUser = () => {
  const seq = `${Date.now()}-${randomBytes(4).toString("hex")}`;
  return {
    email: `testuser${seq}@test.goodandfine.com`,
    password: "test1234",
    name: `Test User ${seq}`,
  };
};

// 1x1 transparent PNG. Product images come from a CDN, and real listings come
// and go (the ones these tests used began answering 404), so serve a stub.
const STUB_PNG = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR4nGNgAAIAAAUAAXpeqz8AAAAASUVORK5CYII=",
  "base64"
);

// Adding an item makes the app look up product images over the internet:
// RapidAPI first, then public CORS proxies. Tests must not depend on those
// third parties. Without this stub, three tests waited on the real services
// and failed whenever they were slow ("Adding..." outlasted the 15 s
// assertion), and every run spent RapidAPI quota. Specs that need particular
// responses register their own routes after this one, and Playwright runs the
// most recently registered matching route first, so they override it.
export async function stubThirdParties(page: Page) {
  await page.route("https://m.media-amazon.com/**", (route) =>
    route.fulfill({ status: 200, contentType: "image/png", body: STUB_PNG })
  );
  await page.route(/rapidapi\.com/, (route) =>
    route.fulfill({
      json: {
        status: "success",
        title: "Stubbed product",
        images: [
          "https://m.media-amazon.com/images/I/stub-1._AC_.jpg",
          "https://m.media-amazon.com/images/I/stub-2._AC_.jpg",
        ],
      },
    })
  );
  await page.route(/corsproxy\.io|allorigins\.win/, (route) => route.abort());
}

export async function signUp(page: Page) {
  const user = createTestUser();
  await page.goto("/");
  await page.getByRole("tab", { name: "Sign Up" }).click();
  await page.getByLabel("Name").fill(user.name);
  await page.getByLabel("Email").fill(user.email);
  await page.getByLabel("Password").fill(user.password);
  await page.getByRole("button", { name: "Sign Up" }).click();
  await expect(page.getByText(`Welcome, ${user.name}`)).toBeVisible({
    timeout: 10000,
  });
  return user;
}

export async function signUpAndCreateWishlist(page: Page) {
  const user = await signUp(page);

  // Create wishlist
  const wishlistName = `Wishlist ${Date.now()}`;
  await page.getByRole("button", { name: "Create New Wishlist" }).click();
  await page.getByLabel("Name").fill(wishlistName);
  await page.getByRole("button", { name: "Create Wishlist" }).click();

  await expect(page.getByText(wishlistName)).toBeVisible();

  // Enter wishlist
  await page.getByText(wishlistName).click();

  return { user, wishlistName };
}
