import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { vi, describe, it, expect, beforeEach } from "vitest";
import { WishlistView } from "./WishlistView";
import * as api from "../utils/api";

vi.mock("../utils/api");
vi.mock("sonner", () => ({ toast: { success: vi.fn(), error: vi.fn() } }));

const wishlist = {
  id: "w1",
  user_id: "u1",
  name: "Birthday",
  description: "Things I like",
  share_token: "tok",
  items: [
    {
      id: "i1",
      title: "Book",
      description: "",
      url: "",
      claimed: false,
      addedAt: "2026-01-01T00:00:00Z",
    },
  ],
  created_at: "2026-01-01T00:00:00Z",
};

describe("editing a wishlist", () => {
  beforeEach(() => vi.clearAllMocks());

  // PATCH /wishlists/{id} answers with the updated wishlist itself, items
  // included (not wrapped in { wishlist }). The view must hand exactly that to
  // onUpdate, otherwise the page loses the wishlist after a rename.
  it("passes the updated wishlist returned by the API to onUpdate", async () => {
    const updated = { ...wishlist, name: "Birthday 2027" };
    vi.mocked(api).updateWishlist.mockResolvedValue(updated);
    const onUpdate = vi.fn();

    render(
      <WishlistView
        wishlist={wishlist}
        isOwner={true}
        accessToken="token"
        onBack={() => {}}
        onUpdate={onUpdate}
        onDelete={() => {}}
      />
    );

    fireEvent.click(screen.getByRole("button", { name: "Edit wishlist details" }));
    fireEvent.change(await screen.findByLabelText(/name/i), {
      target: { value: "Birthday 2027" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() => expect(onUpdate).toHaveBeenCalledTimes(1));
    expect(onUpdate).toHaveBeenCalledWith(updated);
    expect(vi.mocked(api).updateWishlist).toHaveBeenCalledWith("token", "w1", {
      name: "Birthday 2027",
      description: "Things I like",
    });
  });
});
