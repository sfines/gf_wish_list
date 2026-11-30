// Runs in a jsdom whose hostname is not localhost/127.0.0.1, so the module
// cannot fall back to the local API URL.
// @vitest-environment jsdom
// @vitest-environment-options { "url": "https://wishlist.example.com/" }

import { describe, it, expect, vi } from "vitest";
import { getWishlists } from "./api";

global.fetch = vi.fn();

describe("API_BASE_URL on a non-local host", () => {
  it("fails with a configuration error when VITE_API_URL is not set", async () => {
    await expect(getWishlists("token")).rejects.toThrow(
      /VITE_API_URL is not configured/
    );
    expect(global.fetch).not.toHaveBeenCalled();
  });
});
