import { render, screen } from "@testing-library/react";
import { vi, describe, it, expect, beforeEach } from "vitest";

// No signed-in user: a visitor opening a share link.
vi.mock("./utils/supabase-client", () => ({
  createClient: () => ({
    auth: {
      getSession: vi.fn().mockResolvedValue({ data: { session: null } }),
      onAuthStateChange: vi.fn(() => ({
        data: { subscription: { unsubscribe: vi.fn() } },
      })),
    },
  }),
}));

const wishlist = {
  id: "w1",
  user_id: "owner",
  name: "Shared birthday list",
  description: null,
  share_token: "tok-123",
  items: [],
  created_at: "2026-01-01T00:00:00Z",
};

describe("opening a share link", () => {
  beforeEach(() => {
    window.history.pushState({}, "", "/?share=tok-123");
    // GET /wishlists/shared/{token} answers with the wishlist itself, not
    // wrapped in { wishlist }.
    global.fetch = vi.fn().mockResolvedValue(
      new Response(JSON.stringify(wishlist), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      })
    );
  });

  it("shows the shared wishlist", async () => {
    const { default: App } = await import("./App");
    render(<App />);

    expect(
      await screen.findByRole("heading", { name: "Shared birthday list" })
    ).toBeInTheDocument();
    expect(global.fetch).toHaveBeenCalledWith(
      expect.stringContaining("/wishlists/shared/tok-123"),
      expect.anything()
    );
  });
});
