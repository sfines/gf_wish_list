import { describe, it, expect, vi, afterEach, beforeEach } from "vitest";
import {
  addItem,
  deleteItem,
  updateItem,
  getWishlists,
  getWishlist,
  getSharedWishlist,
  getFollowingStatus,
  updateWishlist,
  updateItemClaimed,
  followWishlist,
  ApiError,
  __resetCooldownForTests,
} from "./api";
import { fetchOgImage } from "./fetchOgImage";

// Mock global fetch
global.fetch = vi.fn();

// Mock fetchOgImage
vi.mock("./fetchOgImage", () => ({
  fetchOgImage: vi.fn(),
}));

/**
 * Response-like object with the parts request() reads: ok, status,
 * headers.get() and text().
 */
function apiResponse(
  status: number,
  body: unknown,
  headers: Record<string, string> = {}
) {
  const bodyText = typeof body === "string" ? body : JSON.stringify(body);
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: {
      get: (name: string) => {
        const key = Object.keys(headers).find(
          (candidate) => candidate.toLowerCase() === name.toLowerCase()
        );
        return key === undefined ? null : headers[key];
      },
    },
    text: async () => bodyText,
  };
}

const unavailableProblem = {
  type: "https://wishlist.goodandfine.com/problems/unavailable",
  title: "Service unavailable",
  status: 503,
  detail: "The service is temporarily unavailable.",
  instance: "urn:uuid:6c1e6f10-6f66-4a17-b1d2",
};

describe("api", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    // Default mock implementation for fetchOgImage
    (fetchOgImage as any).mockResolvedValue([]);
    __resetCooldownForTests();
  });

  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllEnvs();
  });

  describe("addItem", () => {
    it("should add an item and return it", async () => {
      const accessToken = "test-token";
      const wishlistId = "wishlist-123";
      const itemData = {
        title: "Test Item",
        description: "A cool item",
        url: "https://example.com",
      };
      const mockResponse = {
        id: "item-456",
        ...itemData,
        wishlist_id: wishlistId,
        claimed: false,
        image_url: "https://example.com/og.png",
        image_urls: ["https://example.com/og.png"],
      };

      // Mock fetchOgImage to return a specific URL for this test
      (fetchOgImage as any).mockResolvedValue(["https://example.com/og.png"]);

      (global.fetch as any).mockResolvedValue(
        apiResponse(201, mockResponse)
      );

      const result = await addItem(accessToken, wishlistId, itemData);

      expect(fetchOgImage).toHaveBeenCalledWith("https://example.com");

      expect(global.fetch).toHaveBeenCalledWith(
        expect.stringContaining(`/wishlists/${wishlistId}/items`),
        expect.objectContaining({
          method: "POST",
          headers: expect.objectContaining({
            Authorization: `Bearer ${accessToken}`,
          }),
          body: expect.stringContaining(JSON.stringify(itemData).slice(1, -1)), // Partial match
        })
      );
      expect(result).toEqual(mockResponse);
    });

    it("should send the OG image result as image_url, not ogImageUrl", async () => {
      (fetchOgImage as any).mockResolvedValue(["https://example.com/og.png"]);

      (global.fetch as any).mockResolvedValue(
        apiResponse(201, { id: "item-456" })
      );

      await addItem("test-token", "wishlist-123", {
        title: "Test Item",
        url: "https://example.com",
      });

      const [, init] = (global.fetch as any).mock.calls[0];
      const body = JSON.parse(init.body);
      expect(body.image_url).toBe("https://example.com/og.png");
      expect(body.image_urls).toEqual(["https://example.com/og.png"]);
      expect(body.ogImageUrl).toBeUndefined();
    });
  });

  describe("deleteItem", () => {
    it("should delete the specified item and tolerate a 204 with no body", async () => {
      const accessToken = "test-token";
      const wishlistId = "wishlist-123";
      const itemId = "item-to-delete";

      (global.fetch as any).mockResolvedValue(apiResponse(204, ""));

      const result = await deleteItem(accessToken, wishlistId, itemId);

      expect(result).toBeUndefined();
      expect(global.fetch).toHaveBeenCalledWith(
        expect.stringContaining(`/wishlists/${wishlistId}/items/${itemId}`),
        expect.objectContaining({
          method: "DELETE",
          headers: expect.objectContaining({
            Authorization: `Bearer ${accessToken}`,
          }),
        })
      );
    });
  });

  describe("updateItem", () => {
    it("should update an item and return it", async () => {
      const accessToken = "test-token";
      const wishlistId = "wishlist-123";
      const itemId = "item-to-update";
      const itemData = {
        title: "Updated Title",
        description: "Updated Desc",
        url: "https://new.example.com",
      };
      const mockResponse = { id: itemId, ...itemData };

      (global.fetch as any).mockResolvedValue(
        apiResponse(200, mockResponse)
      );

      const result = await updateItem(
        accessToken,
        wishlistId,
        itemId,
        itemData
      );

      expect(global.fetch).toHaveBeenCalledWith(
        expect.stringContaining(`/wishlists/${wishlistId}/items/${itemId}`),
        expect.objectContaining({
          method: "PATCH",
          headers: expect.objectContaining({
            Authorization: `Bearer ${accessToken}`,
          }),
          body: expect.stringContaining(JSON.stringify(itemData).slice(1, -1)),
        })
      );
      expect(result).toEqual(mockResponse);
    });

    it("should send the OG image result as image_url, not ogImageUrl", async () => {
      (fetchOgImage as any).mockResolvedValue(["https://example.com/og.png"]);

      (global.fetch as any).mockResolvedValue(
        apiResponse(200, { id: "item-456" })
      );

      await updateItem("test-token", "wishlist-123", "item-456", {
        title: "Updated Title",
        url: "https://example.com",
      });

      const [, init] = (global.fetch as any).mock.calls[0];
      const body = JSON.parse(init.body);
      expect(body.image_url).toBe("https://example.com/og.png");
      expect(body.image_urls).toEqual(["https://example.com/og.png"]);
      expect(body.ogImageUrl).toBeUndefined();
    });
  });

  describe("updateItemClaimed", () => {
    it("PUTs to the claim endpoint without a body to claim an item", async () => {
      const updatedItem = { id: "item-1", claimed: true };
      (global.fetch as any).mockResolvedValue(apiResponse(200, updatedItem));

      const result = await updateItemClaimed("wishlist-1", "item-1", true);

      expect(global.fetch).toHaveBeenCalledWith(
        expect.stringContaining("/wishlists/wishlist-1/items/item-1/claim"),
        expect.objectContaining({ method: "PUT" })
      );
      const [, init] = (global.fetch as any).mock.calls[0];
      expect(init.body).toBeUndefined();
      expect(init.headers.Authorization).toContain("Bearer ");
      expect(result).toEqual(updatedItem);
    });

    it("DELETEs the claim endpoint to release an item", async () => {
      const updatedItem = { id: "item-1", claimed: false };
      (global.fetch as any).mockResolvedValue(apiResponse(200, updatedItem));

      const result = await updateItemClaimed("wishlist-1", "item-1", false);

      expect(global.fetch).toHaveBeenCalledWith(
        expect.stringContaining("/wishlists/wishlist-1/items/item-1/claim"),
        expect.objectContaining({ method: "DELETE" })
      );
      expect(result).toEqual(updatedItem);
    });
  });

  describe("follow", () => {
    it("PUTs to follow and tolerates a 204 with no body", async () => {
      (global.fetch as any).mockResolvedValue(apiResponse(204, ""));

      const result = await followWishlist("test-token", "wishlist-1");

      expect(global.fetch).toHaveBeenCalledWith(
        expect.stringContaining("/wishlists/wishlist-1/follow"),
        expect.objectContaining({ method: "PUT" })
      );
      expect(result).toBeUndefined();
    });
  });

  describe("error bodies (client-error-handling spec)", () => {
    it("raises an ApiError exposing the problem fields, using detail as the message", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(404, {
          type: "about:blank",
          title: "Not Found",
          status: 404,
          detail: "Wishlist not found",
          instance: "urn:uuid:2f2b1c30-8f1e-4f88-a394",
        })
      );

      const error = await getWishlist("token", "wishlist-123").catch(
        (e) => e
      );

      expect(error).toBeInstanceOf(ApiError);
      expect(error).toBeInstanceOf(Error);
      expect(error.name).toBe("ApiError");
      expect(error.status).toBe(404);
      expect(error.message).toBe("Wishlist not found");
      expect(error.detail).toBe("Wishlist not found");
      expect(error.title).toBe("Not Found");
      expect(error.type).toBe("about:blank");
      expect(error.instance).toBe("urn:uuid:2f2b1c30-8f1e-4f88-a394");
      expect(error.retryAfterSeconds).toBeUndefined();
    });

    it("falls back to title when detail is missing", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(400, { type: "about:blank", title: "Bad Request", status: 400 })
      );

      const error = await getWishlists("token").catch((e) => e);

      expect(error).toBeInstanceOf(ApiError);
      expect(error.status).toBe(400);
      expect(error.message).toBe("Bad Request");
    });

    it("derives a generic message from the status for non-JSON bodies", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(502, "<html><body>Bad gateway</body></html>", {
          "Content-Type": "text/html",
        })
      );

      const error = await getSharedWishlist("share-token").catch((e) => e);

      expect(error).toBeInstanceOf(ApiError);
      expect(error.status).toBe(502);
      expect(error.message).toBe("Request failed with status 502");
    });
  });

  describe("retry intervals", () => {
    it("prefers the retry_after body member over the Retry-After header", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(
          503,
          { ...unavailableProblem, retry_after: 3 },
          { "Retry-After": "99" }
        )
      );

      const error = await updateWishlist("token", "wishlist-1", {
        name: "New name",
      }).catch((e) => e);

      expect(error).toBeInstanceOf(ApiError);
      expect(error.retryAfterSeconds).toBe(3);
      expect(error.message).toBe("The service is temporarily unavailable.");
    });

    it("parses an HTTP-date Retry-After header", async () => {
      vi.useFakeTimers();
      const retryDate = new Date(
        Math.floor(Date.now() / 1000) * 1000 + 5000
      ).toUTCString();
      (global.fetch as any).mockResolvedValue(
        apiResponse(503, unavailableProblem, { "Retry-After": retryDate })
      );

      const error = await addItem("token", "wishlist-1", {
        title: "Item",
      }).catch((e) => e);

      expect(error).toBeInstanceOf(ApiError);
      expect(error.retryAfterSeconds).toBe(5);
      expect(global.fetch).toHaveBeenCalledTimes(1);
    });
  });

  describe("cooldown and automatic retries", () => {
    it("waits out the interval and retries an idempotent GET", async () => {
      vi.useFakeTimers();
      (global.fetch as any)
        .mockResolvedValueOnce(
          apiResponse(503, unavailableProblem, { "Retry-After": "2" })
        )
        .mockResolvedValueOnce(
          apiResponse(200, { wishlists: [], following: [] })
        );

      const promise = getWishlists("token");
      await vi.advanceTimersByTimeAsync(0);
      expect(global.fetch).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(1999);
      expect(global.fetch).toHaveBeenCalledTimes(1); // still inside the 2s interval

      await vi.advanceTimersByTimeAsync(1);
      await expect(promise).resolves.toEqual({ wishlists: [], following: [] });
      expect(global.fetch).toHaveBeenCalledTimes(2);
    });

    it("retries a PUT after the interval", async () => {
      vi.useFakeTimers();
      (global.fetch as any)
        .mockResolvedValueOnce(
          apiResponse(503, unavailableProblem, { "Retry-After": "1" })
        )
        .mockResolvedValueOnce(apiResponse(204, ""));

      const promise = followWishlist("token", "wishlist-1");
      await vi.advanceTimersByTimeAsync(0);
      expect(global.fetch).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(999);
      expect(global.fetch).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(1);
      await expect(promise).resolves.toBeUndefined();
      expect(global.fetch).toHaveBeenCalledTimes(2);
    });

    it("retries an idempotent request at most twice", async () => {
      vi.useFakeTimers();
      (global.fetch as any).mockResolvedValue(
        apiResponse(503, unavailableProblem, { "Retry-After": "1" })
      );

      const promise = getWishlists("token").catch((e) => e);
      await vi.runAllTimersAsync();
      const error = await promise;

      expect(error).toBeInstanceOf(ApiError);
      expect(global.fetch).toHaveBeenCalledTimes(3); // initial + 2 retries
    });

    it("does not wait for an interval above 30 seconds", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(429, {
          type: "https://wishlist.goodandfine.com/problems/rate-limited",
          title: "Too many requests",
          status: 429,
          detail: "You are sending requests too quickly.",
          instance: "urn:uuid:0e2c1d5f",
          retry_after: 120,
        })
      );

      const error = await getWishlists("token").catch((e) => e);

      expect(error).toBeInstanceOf(ApiError);
      expect(error.status).toBe(429);
      expect(error.retryAfterSeconds).toBe(120);
      expect(global.fetch).toHaveBeenCalledTimes(1);
    });

    it("never auto-retries a POST", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(503, unavailableProblem, { "Retry-After": "10" })
      );

      const error = await addItem("token", "wishlist-1", {
        title: "Item",
      }).catch((e) => e);

      expect(error).toBeInstanceOf(ApiError);
      expect(error.status).toBe(503);
      expect(error.retryAfterSeconds).toBe(10);
      expect(global.fetch).toHaveBeenCalledTimes(1);
    });

    it("never auto-retries a PATCH", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(503, unavailableProblem, { "Retry-After": "10" })
      );

      const error = await updateWishlist("token", "wishlist-1", {
        name: "New name",
      }).catch((e) => e);

      expect(error).toBeInstanceOf(ApiError);
      expect(error.retryAfterSeconds).toBe(10);
      expect(global.fetch).toHaveBeenCalledTimes(1);
    });

    it("fails fast without a network call when a mutation hits the cooldown", async () => {
      vi.useFakeTimers();
      (global.fetch as any).mockResolvedValue(
        apiResponse(503, unavailableProblem, { "Retry-After": "10" })
      );

      const first = await addItem("token", "wishlist-1", {
        title: "First",
      }).catch((e) => e);
      expect(first).toBeInstanceOf(ApiError);
      expect(global.fetch).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(3000); // 3 seconds later

      const second = await addItem("token", "wishlist-1", {
        title: "Second",
      }).catch((e) => e);
      expect(second).toBeInstanceOf(ApiError);
      expect(second.retryAfterSeconds).toBe(7);
      expect(global.fetch).toHaveBeenCalledTimes(1); // no request was sent
    });

    it("waits out an active cooldown for an idempotent request and then sends it", async () => {
      vi.useFakeTimers();
      (global.fetch as any)
        .mockResolvedValueOnce(
          apiResponse(503, unavailableProblem, { "Retry-After": "10" })
        )
        .mockResolvedValueOnce(apiResponse(200, { is_following: true }));

      // A mutation starts the 10s cooldown and is not retried.
      await addItem("token", "wishlist-1", { title: "Item" }).catch(
        (e) => e
      );
      expect(global.fetch).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(3000);

      const promise = getFollowingStatus("token", "wishlist-1");
      await vi.advanceTimersByTimeAsync(0);
      expect(global.fetch).toHaveBeenCalledTimes(1); // still cooling down

      await vi.advanceTimersByTimeAsync(6999);
      expect(global.fetch).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(1);
      await expect(promise).resolves.toEqual({ is_following: true });
      expect(global.fetch).toHaveBeenCalledTimes(2);
    });

    it("fails fast for an idempotent request when the cooldown is longer than 30 seconds", async () => {
      vi.useFakeTimers();
      (global.fetch as any).mockResolvedValue(
        apiResponse(429, {
          type: "https://wishlist.goodandfine.com/problems/rate-limited",
          title: "Too many requests",
          status: 429,
          detail: "You are sending requests too quickly.",
          instance: "urn:uuid:0e2c1d5f",
          retry_after: 120,
        })
      );

      const first = await getWishlists("token").catch((e) => e);
      expect(first).toBeInstanceOf(ApiError);
      expect(global.fetch).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(3000);

      const second = await getWishlists("token").catch((e) => e);
      expect(second).toBeInstanceOf(ApiError);
      expect(second.retryAfterSeconds).toBe(117);
      expect(global.fetch).toHaveBeenCalledTimes(1);
    });

    it("does not retry or cool down when a 503 carries no interval", async () => {
      (global.fetch as any)
        .mockResolvedValueOnce(apiResponse(503, unavailableProblem))
        .mockResolvedValueOnce(
          apiResponse(200, { wishlists: [], following: [] })
        );

      const first = await getWishlists("token").catch((e) => e);
      expect(first).toBeInstanceOf(ApiError);
      expect(first.retryAfterSeconds).toBeUndefined();
      expect(global.fetch).toHaveBeenCalledTimes(1);

      // No cooldown: the next request is sent immediately.
      await expect(getWishlists("token")).resolves.toEqual({
        wishlists: [],
        following: [],
      });
      expect(global.fetch).toHaveBeenCalledTimes(2);
    });
  });

  describe("API_BASE_URL", () => {
    it("uses VITE_API_URL when set", async () => {
      vi.resetModules();
      vi.stubEnv("VITE_API_URL", "https://api.example.test");
      const api = await import("./api");

      (global.fetch as any).mockResolvedValue(
        apiResponse(200, { wishlists: [], following: [] })
      );

      await api.getWishlists("token");

      expect(global.fetch).toHaveBeenCalledWith(
        "https://api.example.test/wishlists",
        expect.anything()
      );
    });

    it("defaults to the local API when served from localhost and VITE_API_URL is unset", async () => {
      (global.fetch as any).mockResolvedValue(
        apiResponse(200, { wishlists: [], following: [] })
      );

      await getWishlists("token");

      expect(global.fetch).toHaveBeenCalledWith(
        "http://127.0.0.1:8080/wishlists",
        expect.anything()
      );
    });
  });
});
