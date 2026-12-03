import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { toast } from "sonner";
import { WishlistView } from "./WishlistView";
import { __resetCooldownForTests } from "../utils/api";

vi.mock("sonner", () => ({
  toast: {
    success: vi.fn(),
    error: vi.fn(),
  },
}));

global.fetch = vi.fn();

const mockWishlist = {
  id: "1",
  name: "Test Wishlist",
  description: "A test wishlist",
  share_token: "abc123",
  items: [],
  created_at: new Date().toISOString(),
};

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
      get: (name: string) => headers[name] ?? null,
    },
    text: async () => bodyText,
  };
}

async function submitAddItemForm() {
  fireEvent.click(screen.getByText("Add Item"));
  fireEvent.change(screen.getByLabelText("Title"), {
    target: { value: "New Item" },
  });
  // Click the submit button inside the dialog
  const addButtons = screen.getAllByText("Add Item");
  fireEvent.click(addButtons[addButtons.length - 1]);
}

describe("WishlistView API error toasts (client-error-handling spec)", () => {
  beforeEach(() => {
    vi.resetAllMocks();
    __resetCooldownForTests();
  });

  it("shows the problem detail and the retry wait when adding an item fails with 503", async () => {
    (global.fetch as any).mockResolvedValue(
      apiResponse(
        503,
        {
          type: "https://wishlist.goodandfine.com/problems/unavailable",
          title: "Service unavailable",
          status: 503,
          detail: "The wishlist service is having a short break.",
          instance: "urn:uuid:bc0ffee0-dead-beef",
        },
        { "Retry-After": "10" }
      )
    );

    render(
      <WishlistView
        wishlist={mockWishlist}
        isOwner={true}
        accessToken="test-token"
        onBack={() => {}}
        onUpdate={() => {}}
        onDelete={() => {}}
      />
    );

    await submitAddItemForm();

    await waitFor(() => {
      expect(toast.error).toHaveBeenCalledWith(
        "The wishlist service is having a short break.",
        { description: "Try again in 10 seconds" }
      );
    });
  });

  it("shows the existing generic message for non-API errors", async () => {
    (global.fetch as any).mockRejectedValue(new TypeError("Failed to fetch"));

    render(
      <WishlistView
        wishlist={mockWishlist}
        isOwner={true}
        accessToken="test-token"
        onBack={() => {}}
        onUpdate={() => {}}
        onDelete={() => {}}
      />
    );

    await submitAddItemForm();

    await waitFor(() => {
      expect(toast.error).toHaveBeenCalledWith("Failed to add item");
    });
  });
});
