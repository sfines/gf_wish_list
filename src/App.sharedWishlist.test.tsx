import { render, screen, fireEvent } from "@testing-library/react";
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

  // The visitor has no account. Until the wishlist has loaded (or failed) the
  // page must not fall through to the sign-in form, which is what a visitor
  // would otherwise see for the whole duration of a slow request.
  it("shows a loading state, not the sign-in form, while the wishlist loads", async () => {
    global.fetch = vi.fn().mockReturnValue(new Promise(() => {})); // never settles
    const { default: App } = await import("./App");
    render(<App />);

    expect(await screen.findByText(/Loading wishlist/)).toBeInTheDocument();
    expect(screen.queryByText(/Sign in or create an account/)).toBeNull();
  });

  it("explains a link that does not match a wishlist, and offers a way out", async () => {
    global.fetch = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({ type: "about:blank", title: "Not Found", status: 404, detail: "The requested resource was not found." }),
        { status: 404, headers: { "Content-Type": "application/problem+json" } }
      )
    );
    const { default: App } = await import("./App");
    render(<App />);

    expect(await screen.findByRole("heading", { name: "Wishlist unavailable" })).toBeInTheDocument();
    expect(screen.queryByText(/Sign in or create an account/)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Go to sign in" }));
    expect(await screen.findByText(/Sign in or create an account/)).toBeInTheDocument();
    expect(window.location.search).toBe("");
  });

  it("offers to try again when the service is unavailable", async () => {
    const down = () =>
      new Response(JSON.stringify({ title: "Service Unavailable", status: 503, detail: "The service is temporarily unavailable." }), {
        status: 503,
        headers: { "Content-Type": "application/problem+json" },
      });
    global.fetch = vi.fn().mockImplementationOnce(async () => down()).mockResolvedValue(
      new Response(JSON.stringify(wishlist), { status: 200, headers: { "Content-Type": "application/json" } })
    );
    const { default: App } = await import("./App");
    render(<App />);

    const retry = await screen.findByRole("button", { name: "Try again" }, { timeout: 4000 });
    fireEvent.click(retry);
    expect(await screen.findByRole("heading", { name: "Shared birthday list" })).toBeInTheDocument();
  });

  // Errors that are not an API answer (the browser could not reach the API, or
  // the build is missing its API URL) carry technical text. Visitors get a plain
  // sentence; the detail goes to the console.
  it("hides technical error text from the visitor", async () => {
    global.fetch = vi.fn().mockRejectedValue(new TypeError("Failed to fetch"));
    const { default: App } = await import("./App");
    render(<App />);

    expect(await screen.findByRole("heading", { name: "Wishlist unavailable" })).toBeInTheDocument();
    expect(screen.queryByText(/Failed to fetch|VITE_API_URL/)).toBeNull();
    expect(screen.getByText(/could not be loaded/i)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
  });
});
