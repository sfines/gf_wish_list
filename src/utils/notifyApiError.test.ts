import { describe, it, expect, vi, beforeEach } from "vitest";
import { toast } from "sonner";
import { ApiError } from "./api";
import { notifyApiError } from "./notifyApiError";

vi.mock("sonner", () => ({
  toast: {
    error: vi.fn(),
  },
}));

describe("notifyApiError", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("shows the problem detail and the wait for an ApiError with a retry interval", () => {
    const error = new ApiError("The service is temporarily unavailable.", {
      status: 503,
      detail: "The service is temporarily unavailable.",
      retryAfterSeconds: 10,
    });

    notifyApiError(error, "Failed to add item");

    expect(toast.error).toHaveBeenCalledWith(
      "The service is temporarily unavailable.",
      { description: "Try again in 10 seconds" }
    );
    expect(toast.error).toHaveBeenCalledTimes(1);
  });

  it("shows only the message for an ApiError without a retry interval", () => {
    const error = new ApiError("Wishlist not found", {
      status: 404,
      detail: "Wishlist not found",
    });

    notifyApiError(error, "Failed to add item");

    expect(toast.error).toHaveBeenCalledWith("Wishlist not found");
    expect(toast.error).toHaveBeenCalledTimes(1);
  });

  it("shows the fallback for non-API errors", () => {
    notifyApiError(new TypeError("Failed to fetch"), "Failed to add item");

    expect(toast.error).toHaveBeenCalledWith("Failed to add item");
    expect(toast.error).toHaveBeenCalledTimes(1);
  });
});
