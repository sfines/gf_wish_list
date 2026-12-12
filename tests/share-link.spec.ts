import { test, expect, Browser, Page } from "@playwright/test";
import {
  signUpAndCreateWishlist,
  stubThirdParties,
} from "./helpers";

// A share link is meant for people who have no account. They must land on the
// wishlist, never on the sign-in page, including while it is still loading.

const SHARE_LOAD_DELAY_MS = 2000;

async function createSharedWishlist(browser: Browser) {
  const owner = await browser.newContext();
  const page = await owner.newPage();
  await stubThirdParties(page);
  const { wishlistName } = await signUpAndCreateWishlist(page);
  await page.getByRole("button", { name: "Share" }).click();
  const shareUrl = await page.locator("input[readonly]").inputValue();
  await owner.close();
  return { shareUrl, wishlistName };
}

// A visitor with a brand-new browser profile: no session, no storage. The page
// also records whether the sign-in page was ever put on screen, even for a single
// frame: Playwright's retrying assertions would otherwise pass as soon as the
// form had gone again.
async function visitor(browser: Browser) {
  const context = await browser.newContext();
  const page = await context.newPage();
  await stubThirdParties(page);
  await page.addInitScript(() => {
    (window as any).__sawSignIn = false;
    new MutationObserver(() => {
      if (document.body?.innerText.includes("Sign in or create an account")) {
        (window as any).__sawSignIn = true;
      }
    }).observe(document, { childList: true, subtree: true });
  });
  return { context, page };
}

const neverSawSignIn = async (page: Page) =>
  expect(await page.evaluate(() => (window as any).__sawSignIn)).toBe(false);

test.describe("Opening a share link without an account", () => {
  test("shows the wishlist and never the sign-in page", async ({ browser }) => {
    const { shareUrl, wishlistName } = await createSharedWishlist(browser);
    const { context, page } = await visitor(browser);

    await page.goto(shareUrl);
    await expect(
      page.getByRole("heading", { name: wishlistName })
    ).toBeVisible();
    await neverSawSignIn(page);
    await context.close();
  });

  test("shows a loading state, not the sign-in page, while the wishlist loads", async ({
    browser,
  }) => {
    const { shareUrl, wishlistName } = await createSharedWishlist(browser);
    const { context, page } = await visitor(browser);

    // A slow API: a cold Cloud Run instance, a poor connection.
    await page.route("**/wishlists/shared/**", async (route) => {
      await new Promise((r) => setTimeout(r, SHARE_LOAD_DELAY_MS));
      await route.continue();
    });

    await page.goto(shareUrl);
    await expect(page.getByText("Loading wishlist")).toBeVisible();
    await neverSawSignIn(page); // checked mid-request, not after the fact

    await expect(
      page.getByRole("heading", { name: wishlistName })
    ).toBeVisible({ timeout: SHARE_LOAD_DELAY_MS + 10000 });
    await neverSawSignIn(page);
    await context.close();
  });

  test("explains a link that cannot be loaded instead of showing the sign-in page", async ({
    browser,
  }) => {
    const { context, page } = await visitor(browser);

    await page.goto("/?share=00000000-0000-0000-0000-000000000000");
    await expect(page.getByRole("heading", { name: "Wishlist unavailable" })).toBeVisible();
    await neverSawSignIn(page);

    // The way out leads to the normal sign-in page.
    await page.getByRole("button", { name: "Go to sign in" }).click();
    await expect(page.getByRole("tab", { name: "Sign Up" })).toBeVisible();
    expect(new URL(page.url()).search).toBe("");
    await context.close();
  });
});

// Wishlists created before share tokens existed have none. Sharing one used to
// produce "https://.../?share=null", which opens the sign-in page.
test.describe("Sharing a wishlist that has no share token yet", () => {
  test("gives the owner a working link", async ({ browser }) => {
    const owner = await browser.newContext();
    const page = await owner.newPage();
    await stubThirdParties(page);

    // Learn where Supabase is, and its public key, from the app's own sign-in.
    let supabase: { origin: string; apikey: string } | undefined;
    page.on("request", (r) => {
      const m = r.url().match(/^(.*)\/auth\/v1\//);
      if (m && r.headers()["apikey"]) {
        supabase = { origin: m[1], apikey: r.headers()["apikey"] };
      }
    });
    const { wishlistName } = await signUpAndCreateWishlist(page);

    // Make it a legacy wishlist: as its owner, clear the token.
    expect(supabase, "the app signed in through Supabase").toBeTruthy();
    const accessToken = await page.evaluate(() => {
      const key = Object.keys(localStorage).find((k) => k.endsWith("-auth-token"));
      return JSON.parse(localStorage.getItem(key!)!).access_token as string;
    });
    const cleared = await page.request.patch(
      `${supabase!.origin}/rest/v1/wishlists?name=eq.${encodeURIComponent(wishlistName)}`,
      {
        headers: {
          apikey: supabase!.apikey,
          Authorization: `Bearer ${accessToken}`,
          Prefer: "return=representation",
        },
        data: { share_token: null },
      }
    );
    expect(cleared.ok()).toBe(true);
    const rows = await cleared.json();
    expect(rows).toHaveLength(1);
    expect(rows[0].share_token).toBeNull();

    // The owner opens it afresh and shares it.
    await page.reload();
    await page.getByText(wishlistName).click();
    await page.getByRole("button", { name: "Share" }).click();
    const link = page.locator("input[readonly]");
    await expect(link).toHaveValue(/\?share=[0-9a-f-]{36}$/);
    const shareUrl = await link.inputValue();
    expect(shareUrl).not.toContain("null");

    // Asking again (closing and reopening the dialog) keeps the same link.
    await page.keyboard.press("Escape");
    await page.getByRole("button", { name: "Share" }).click();
    await expect(page.locator("input[readonly]")).toHaveValue(shareUrl);
    await owner.close();

    // Someone with no account opens it and sees the wishlist.
    const { context, page: guest } = await visitor(browser);
    await guest.goto(shareUrl);
    await expect(
      guest.getByRole("heading", { name: wishlistName })
    ).toBeVisible();
    await neverSawSignIn(guest);
    await context.close();
  });
});
